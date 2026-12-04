// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/query"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// Progress is reported while an import runs.
type Progress struct {
	Statements int   `json:"statements"`
	Bytes      int64 `json:"bytes"`
}

// Failure tells where an import stopped.
type Failure struct {
	Statement int    `json:"statement"`
	Line      int    `json:"line"`
	SQL       string `json:"sql"`
	Number    uint16 `json:"number,omitempty"`
	SQLState  string `json:"sqlstate,omitempty"`
	Message   string `json:"message"`
}

// fromDB takes the server's error number or SQLSTATE and its bare message.
func (f *Failure) fromDB(err error) {
	if me := asMySQL(err); me != nil {
		f.Number, f.Message = me.Number, me.Message
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		f.SQLState, f.Message = pe.Code, pe.Message
	}
}

func (f *Failure) Error() string {
	return fmt.Sprintf("statement %d (line %d): %s", f.Statement, f.Line, f.Message)
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Decompress returns r, unpacked when it starts with the gzip magic bytes.
func Decompress(r io.Reader) (io.Reader, error) {
	br := bufio.NewReader(r)
	magic, err := br.Peek(2)
	if err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		return gzip.NewReader(br)
	}
	return br, nil
}

// maxStatement stops a runaway statement, such as an unclosed quote, from filling memory.
const maxStatement = 64 << 20

// ImportSQL runs a script statement by statement on one connection, in the given database.
// report is called at most every interval; the first failing statement stops the import.
func ImportSQL(ctx context.Context, db *sql.DB, database string, r io.Reader, timeout time.Duration, report func(Progress)) (Progress, error) {
	var p Progress
	cr := &countingReader{r: r}
	in, err := Decompress(cr)
	if err != nil {
		return p, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return p, err
	}
	defer func() { _ = conn.Close() }()
	if database != "" {
		if _, err := conn.ExecContext(ctx, "USE "+dialect.QuoteIdent(database)); err != nil {
			return p, err
		}
	}
	sp := query.NewSplitter(in)
	sp.MaxStatement = maxStatement
	return runStatements(ctx, conn, sp.Next, cr, timeout, report)
}

// ImportSQLPG runs a PostgreSQL SQL file statement by statement on db, a pool of the database it goes into.
// Data from pg_dump's plain format comes as COPY ... FROM stdin, which only psql reads; such dumps
// need pg_dump --inserts.
func ImportSQLPG(ctx context.Context, db *sql.DB, r io.Reader, timeout time.Duration, report func(Progress)) (Progress, error) {
	cr := &countingReader{r: r}
	in, err := Decompress(cr)
	if err != nil {
		return Progress{}, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return Progress{}, err
	}
	defer func() { _ = conn.Close() }()
	sp := query.NewSplitterPG(in)
	sp.MaxStatement = maxStatement
	next := func() (query.Statement, error) {
		st, err := sp.Next()
		if err == nil && copyStdinRe.MatchString(st.SQL) {
			return st, &Failure{Line: st.Line, SQL: preview(st.SQL), Message: "COPY ... FROM stdin is psql's own format; dump with pg_dump --inserts, or load the file with psql"}
		}
		return st, err
	}
	return runStatements(ctx, conn, next, cr, timeout, report)
}

var copyStdinRe = regexp.MustCompile(`(?is)^COPY\b.*\bFROM\s+stdin\b`)

// runStatements executes statements from next on one connection, reporting progress as it goes.
func runStatements(ctx context.Context, conn *sql.Conn, next func() (query.Statement, error), cr *countingReader, timeout time.Duration, report func(Progress)) (Progress, error) {
	var p Progress
	last := time.Now()
	for {
		st, err := next()
		if errors.Is(err, io.EOF) {
			p.Bytes = cr.n
			return p, nil
		}
		var f *Failure
		if errors.As(err, &f) {
			f.Statement = p.Statements + 1
			return p, f
		}
		if err != nil {
			return p, &Failure{Statement: p.Statements + 1, Message: err.Error()}
		}
		sctx, cancel := ctx, context.CancelFunc(func() {})
		if timeout > 0 {
			sctx, cancel = context.WithTimeout(ctx, timeout)
		}
		_, err = conn.ExecContext(sctx, st.SQL)
		cancel()
		if err != nil {
			f := &Failure{Statement: p.Statements + 1, Line: st.Line, SQL: preview(st.SQL), Message: err.Error()}
			f.fromDB(err)
			return p, f
		}
		p.Statements++
		p.Bytes = cr.n
		if report != nil && time.Since(last) > 500*time.Millisecond {
			report(p)
			last = time.Now()
		}
	}
}

func preview(s string) string {
	if r := []rune(s); len(r) > 300 {
		return string(r[:300]) + "…"
	}
	return s
}

// ImportFormats are the file formats that load rows into one table.
var ImportFormats = map[string]bool{"csv": true, "json": true, "xlsx": true}

// ImportTable inserts the rows of a CSV, JSON or XLSX file into a table; the header row, or each
// object's keys, name the columns. Generated columns are skipped. Rows are committed in batches,
// so a failure keeps earlier batches.
func ImportTable(ctx context.Context, db *sql.DB, t browse.Table, format string, r io.Reader, report func(Progress)) (Progress, error) {
	var p Progress
	cr := &countingReader{r: r}
	in, err := Decompress(cr)
	if err != nil {
		return p, err
	}
	var src rowSource
	switch format {
	case "csv":
		src, err = newCSVSource(in)
	case "json":
		src, err = newJSONSource(in)
	case "xlsx":
		src, err = newXLSXSource(in, XLSXMaxImport)
	default:
		err = fmt.Errorf("unknown format %q", format)
	}
	if err != nil {
		var f *Failure
		if errors.As(err, &f) {
			return p, f
		}
		return p, &Failure{Statement: 1, Line: 1, Message: err.Error()}
	}
	byName := map[string]schema.Column{}
	for _, c := range t.Columns {
		byName[c.Name] = c
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer func() { _ = tx.Rollback() }()
	last := time.Now()
	for {
		row, line, err := src.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return p, &Failure{Statement: p.Statements + 1, Line: line, Message: err.Error()}
		}
		values := map[string]any{}
		for name, v := range row {
			c, ok := byName[name]
			if !ok {
				return p, &Failure{Statement: p.Statements + 1, Line: line, Message: fmt.Sprintf("unknown column %q", name)}
			}
			if c.Generated {
				continue
			}
			if _, empty := v.(blank); empty {
				// an empty cell is NULL where allowed, otherwise the column's default applies
				if !c.Nullable {
					continue
				}
				v = nil
			}
			values[name] = v
		}
		q, err := browse.BuildInsert(t, values)
		if err != nil {
			return p, &Failure{Statement: p.Statements + 1, Line: line, Message: err.Error()}
		}
		if _, err := tx.ExecContext(ctx, q.Exec(), q.Args...); err != nil {
			f := &Failure{Statement: p.Statements + 1, Line: line, SQL: preview(q.Display()), Message: err.Error()}
			f.fromDB(err)
			return p, f
		}
		p.Statements++
		if p.Statements%1000 == 0 {
			if err := tx.Commit(); err != nil {
				return p, err
			}
			if tx, err = db.BeginTx(ctx, nil); err != nil {
				return p, err
			}
		}
		p.Bytes = cr.n
		if report != nil && time.Since(last) > 500*time.Millisecond {
			report(p)
			last = time.Now()
		}
	}
	p.Bytes = cr.n
	return p, tx.Commit()
}
