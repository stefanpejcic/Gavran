// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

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
	Message   string `json:"message"`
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
	last := time.Now()
	for {
		st, err := sp.Next()
		if errors.Is(err, io.EOF) {
			p.Bytes = cr.n
			return p, nil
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
			if me := asMySQL(err); me != nil {
				f.Number, f.Message = me.Number, me.Message
			}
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

// ImportCSV inserts rows into a table; the header row names the columns. Generated columns are
// skipped, and \N means NULL. Rows are committed in batches, so a failure keeps earlier batches.
func ImportCSV(ctx context.Context, db *sql.DB, database, table string, cols []schema.Column, key []string, r io.Reader, report func(Progress)) (Progress, error) {
	var p Progress
	cr := &countingReader{r: r}
	in, err := Decompress(cr)
	if err != nil {
		return p, err
	}
	cw := csv.NewReader(in)
	cw.ReuseRecord = true
	cw.FieldsPerRecord = -1
	header, err := cw.Read()
	if err != nil {
		return p, &Failure{Statement: 1, Line: 1, Message: "missing header row"}
	}
	byName := map[string]schema.Column{}
	for _, c := range cols {
		byName[c.Name] = c
	}
	names := make([]string, len(header))
	for i, h := range header {
		h = strings.TrimPrefix(strings.TrimSpace(h), "\xef\xbb\xbf")
		c, ok := byName[h]
		if !ok {
			return p, &Failure{Statement: 1, Line: 1, Message: fmt.Sprintf("unknown column %q", h)}
		}
		if !c.Generated {
			names[i] = h
		}
	}
	t := browse.Table{Database: database, Name: table, Columns: cols, Key: key}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer func() { _ = tx.Rollback() }()
	last := time.Now()
	for line := 2; ; line++ {
		rec, err := cw.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return p, &Failure{Statement: p.Statements + 1, Line: line, Message: err.Error()}
		}
		if len(rec) != len(names) {
			return p, &Failure{Statement: p.Statements + 1, Line: line, Message: fmt.Sprintf("expected %d fields, found %d", len(names), len(rec))}
		}
		values := map[string]any{}
		for i, v := range rec {
			if names[i] == "" {
				continue
			}
			if v == NullCSV {
				values[names[i]] = nil
			} else {
				values[names[i]] = v
			}
		}
		q, err := browse.BuildInsert(t, values)
		if err != nil {
			return p, &Failure{Statement: p.Statements + 1, Line: line, Message: err.Error()}
		}
		if _, err := tx.ExecContext(ctx, q.SQL, q.Args...); err != nil {
			f := &Failure{Statement: p.Statements + 1, Line: line, SQL: preview(q.Display()), Message: err.Error()}
			if me := asMySQL(err); me != nil {
				f.Number, f.Message = me.Number, me.Message
			}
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
