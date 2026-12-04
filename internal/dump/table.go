// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// TableFormats are the formats one table exports to, besides SQL.
var TableFormats = map[string]string{
	"csv":  "text/csv; charset=utf-8",
	"json": "application/json; charset=utf-8",
	"md":   "text/markdown; charset=utf-8",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// ErrFormat is returned for a format TableFormats does not list.
var ErrFormat = errors.New("dump: unknown format")

// sink receives a table's rows one at a time, so an export never holds the table in memory.
type sink interface {
	header(cols []schema.Column) error
	row(cols []schema.Column, raw []sql.RawBytes) error
	close() error
}

func newSink(format, table string, out io.Writer) (sink, error) {
	switch format {
	case "csv":
		bw := bufio.NewWriterSize(out, 64<<10)
		return &csvSink{bw: bw, w: csv.NewWriter(bw)}, nil
	case "json":
		return &jsonSink{w: bufio.NewWriterSize(out, 64<<10)}, nil
	case "md":
		return &markdownSink{w: bufio.NewWriterSize(out, 64<<10)}, nil
	case "xlsx":
		return newXLSXSink(out, table), nil
	}
	return nil, ErrFormat
}

// ExportTable writes one table, or the rows matching where, in a format from TableFormats.
// Times are written in UTC, spatial values as WKT and bytes as 0x hex, as in the SQL export.
func ExportTable(ctx context.Context, db *sql.DB, database, table, where string, args []any, format string, out io.Writer) error {
	s, err := newSink(format, table, out)
	if err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "SET SESSION time_zone = '+00:00'"); err != nil {
		return err
	}
	cols, err := dataColumns(ctx, conn, database, table)
	if err != nil {
		return err
	}
	if len(cols) == 0 {
		return ErrUnknownTable
	}
	exprs := make([]string, len(cols))
	for i, c := range cols {
		exprs[i] = dialect.QuoteIdent(c.Name)
		if c.Kind == "spatial" {
			exprs[i] = "ST_AsText(" + exprs[i] + ")"
		}
	}
	//nolint:gosec // identifiers are quoted
	q := "SELECT " + strings.Join(exprs, ", ") + " FROM " + qualified(database, table)
	if where != "" {
		q += " WHERE " + where
	}
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if err := s.header(cols); err != nil {
		return err
	}
	raw := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if err := s.row(cols, raw); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return s.close()
}

// ExportTablePG writes the rows of a PostgreSQL table, or those matching where, as CSV, JSON, Markdown or XLSX.
// where uses ? placeholders, numbered here; bytea arrives as \x and hex digits and is handed on as bytes.
func ExportTablePG(ctx context.Context, db *sql.DB, nsp, table string, cols []schema.Column, where string, args []any, format string, out io.Writer) error {
	s, err := newSink(format, table, out)
	if err != nil {
		return err
	}
	if len(cols) == 0 {
		return ErrUnknownTable
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// dates in the file read the same wherever the server is
	if _, err := conn.ExecContext(ctx, "SET TIME ZONE 'UTC'"); err != nil {
		return err
	}
	exprs := make([]string, len(cols))
	for i, c := range cols {
		exprs[i] = dialect.QuoteIdentPG(c.Name)
	}
	q := "SELECT " + strings.Join(exprs, ", ") + " FROM " + dialect.QuoteIdentPG(nsp) + "." + dialect.QuoteIdentPG(table)
	if where != "" {
		q += " WHERE " + where
	}
	//nolint:gosec // identifiers are quoted and values are placeholders
	rows, err := conn.QueryContext(ctx, dialect.Dollar(q), args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if err := s.header(cols); err != nil {
		return err
	}
	raw := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	row := make([]sql.RawBytes, len(cols))
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		for i, b := range raw {
			row[i] = b
			if cols[i].Kind == "binary" && len(b) >= 2 && b[0] == '\\' && b[1] == 'x' {
				if d, err := hex.DecodeString(string(b[2:])); err == nil {
					row[i] = d
				}
			}
		}
		if err := s.row(cols, row); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return s.close()
}
