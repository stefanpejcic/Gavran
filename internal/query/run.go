// SPDX-License-Identifier: GPL-3.0-or-later

package query

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Cell previews, matching the browse grid.
const (
	binaryPreview = 64
	textPreview   = 4000
)

// Column describes one result column.
type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Error is a MySQL error as the server sent it.
type Error struct {
	Number  uint16 `json:"number"`
	Message string `json:"message"`
}

// Result is the outcome of one statement.
type Result struct {
	SQL       string   `json:"sql"`
	Line      int      `json:"line"`
	Columns   []Column `json:"columns,omitempty"`
	Rows      [][]any  `json:"rows,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
	Affected  *int64   `json:"affected,omitempty"`
	InsertID  int64    `json:"insertId,omitempty"`
	Warnings  int      `json:"warnings,omitempty"`
	Ms        int64    `json:"ms"`
	Error     *Error   `json:"error,omitempty"`
}

// Options control one run.
type Options struct {
	Database string
	MaxRows  int
	Timeout  time.Duration
	Server   dialect.Server
	// MaxStatements stops a paste of thousands of statements from holding the connection for long
	MaxStatements int
}

// BinaryCell and TextCell have the same shape as the browse grid's, so the client renders both alike.
type BinaryCell struct {
	Hex  string `json:"hex"`
	Size int64  `json:"size"`
}

// TextCell is a long text cut for display.
type TextCell struct {
	Text   string `json:"text"`
	Length int64  `json:"length"`
}

// resultKeywords start statements that return rows.
var resultKeywords = map[string]bool{
	"SELECT": true, "SHOW": true, "DESCRIBE": true, "DESC": true, "EXPLAIN": true, "WITH": true, "VALUES": true,
	"TABLE": true, "CALL": true, "CHECK": true, "ANALYZE": true, "OPTIMIZE": true, "REPAIR": true, "CHECKSUM": true, "HELP": true, "(": true,
}

// firstKeyword skips comments and returns the statement's first word in upper case.
func firstKeyword(q string) string {
	for {
		q = strings.TrimLeft(q, " \t\r\n")
		switch {
		case strings.HasPrefix(q, "--"), strings.HasPrefix(q, "#"):
			i := strings.IndexByte(q, '\n')
			if i < 0 {
				return ""
			}
			q = q[i+1:]
		case strings.HasPrefix(q, "/*!"):
			// conditional comments run, so look inside
			q = strings.TrimLeft(q[3:], "0123456789")
		case strings.HasPrefix(q, "/*"):
			i := strings.Index(q, "*/")
			if i < 0 {
				return ""
			}
			q = q[i+2:]
		default:
			if strings.HasPrefix(q, "(") {
				return "("
			}
			end := strings.IndexFunc(q, func(r rune) bool { return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && r != '_' })
			if end < 0 {
				end = len(q)
			}
			return strings.ToUpper(q[:end])
		}
	}
}

// ReturnsRows guesses from the first keyword whether a statement yields a result set.
func ReturnsRows(q string) bool { return resultKeywords[firstKeyword(q)] }

// Destructive reports statements the UI must confirm: DROP, TRUNCATE, and DELETE or UPDATE without WHERE.
func Destructive(q string) bool {
	switch firstKeyword(q) {
	case "DROP", "TRUNCATE":
		return true
	case "DELETE", "UPDATE":
		return !strings.Contains(strings.ToUpper(stripLiterals(q)), "WHERE")
	}
	return false
}

// stripLiterals blanks strings and quoted names, so a WHERE inside them does not count.
func stripLiterals(q string) string {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(q); i++ {
		c := q[i]
		switch {
		case quote != 0:
			if c == '\\' && quote != '`' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Session runs statements on one connection, so USE, variables and temporary tables carry from one statement to the next.
type Session struct {
	conn *sql.Conn
	db   *sql.DB
	id   int64
	o    Options
}

// Open takes a connection from db and applies the time limit and the default database.
func Open(ctx context.Context, db *sql.DB, o Options) (*Session, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	s := &Session{conn: conn, db: db, o: o}
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&s.id); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if o.Timeout > 0 {
		var set string
		if o.Server.Flavor == dialect.MariaDB {
			set = "SET SESSION max_statement_time = " + strconv.FormatFloat(o.Timeout.Seconds(), 'f', 3, 64)
		} else {
			// MySQL applies it to SELECT only; the context deadline and KILL cover the rest
			set = "SET SESSION max_execution_time = " + strconv.FormatInt(o.Timeout.Milliseconds(), 10)
		}
		if _, err := conn.ExecContext(ctx, set); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	if o.Database != "" {
		if _, err := conn.ExecContext(ctx, "USE "+dialect.QuoteIdent(o.Database)); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return s, nil
}

// ConnectionID is the server thread running this session, for KILL QUERY.
func (s *Session) ConnectionID() int64 { return s.id }

// Close returns the connection.
func (s *Session) Close() error { return s.conn.Close() }

// Kill stops the running statement from another connection; the driver alone would only drop the socket.
func Kill(db *sql.DB, id int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, "KILL QUERY "+strconv.FormatInt(id, 10))
	return err
}

// Exec runs one statement, cancelling it on the server when ctx ends.
func (s *Session) Exec(ctx context.Context, st Statement) Result {
	res := Result{SQL: st.SQL, Line: st.Line}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = Kill(s.db, s.id)
		case <-done:
		}
	}()

	start := time.Now()
	var err error
	if ReturnsRows(st.SQL) {
		err = s.query(ctx, st.SQL, &res)
	} else {
		var r sql.Result
		if r, err = s.conn.ExecContext(ctx, st.SQL); err == nil {
			n, _ := r.RowsAffected()
			res.Affected = &n
			res.InsertID, _ = r.LastInsertId()
		}
	}
	res.Ms = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = toError(ctx, err)
		return res
	}
	var warnings int
	if s.conn.QueryRowContext(ctx, "SELECT @@warning_count").Scan(&warnings) == nil {
		res.Warnings = warnings
	}
	return res
}

func (s *Session) query(ctx context.Context, q string, res *Result) error {
	rows, err := s.conn.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	// CALL can return several result sets; the last one with columns is shown
	for {
		types, err := rows.ColumnTypes()
		if err != nil {
			return err
		}
		if len(types) > 0 {
			res.Columns = make([]Column, len(types))
			for i, t := range types {
				res.Columns[i] = Column{Name: t.Name(), Type: t.DatabaseTypeName()}
			}
			res.Rows = [][]any{}
			res.Truncated = false
			raw := make([]sql.RawBytes, len(types))
			ptrs := make([]any, len(raw))
			for i := range raw {
				ptrs[i] = &raw[i]
			}
			for rows.Next() {
				if len(res.Rows) >= s.o.MaxRows {
					res.Truncated = true
					// keep reading so the connection stays usable, without keeping the rows
					continue
				}
				if err := rows.Scan(ptrs...); err != nil {
					return err
				}
				row := make([]any, len(raw))
				for i, b := range raw {
					row[i] = encode(res.Columns[i].Type, b)
				}
				res.Rows = append(res.Rows, row)
			}
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if !rows.NextResultSet() {
			break
		}
	}
	return rows.Err()
}

func encode(typ string, b sql.RawBytes) any {
	if b == nil {
		return nil
	}
	switch typ {
	case "BLOB", "TINYBLOB", "MEDIUMBLOB", "LONGBLOB", "BINARY", "VARBINARY", "GEOMETRY", "BIT":
		n := len(b)
		if n > binaryPreview {
			b = b[:binaryPreview]
		}
		return BinaryCell{Hex: hex.EncodeToString(b), Size: int64(n)}
	}
	if len(b) > textPreview*4 || utf8.RuneCount(b) > textPreview {
		r := []rune(string(b))
		if len(r) > textPreview {
			return TextCell{Text: string(r[:textPreview]), Length: int64(len(r))}
		}
	}
	return string(b)
}

func toError(ctx context.Context, err error) *Error {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return &Error{Number: me.Number, Message: me.Message}
	}
	if ctx.Err() != nil {
		return &Error{Number: 1317, Message: "Query execution was interrupted"}
	}
	return &Error{Message: err.Error()}
}
