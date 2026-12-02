// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"io"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// NullCSV marks NULL in CSV, as MySQL's own LOAD DATA and SELECT INTO OUTFILE do.
const NullCSV = `\N`

// csvSafe keeps a cell from being read as a formula by spreadsheet programs.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		// numbers with a sign are data, not formulas
		if len(s) > 1 && (s[0] == '-' || s[0] == '+') && (s[1] >= '0' && s[1] <= '9' || s[1] == '.') {
			return s
		}
		return "'" + s
	}
	return s
}

// ExportCSV writes one table with a header row. Bytes are written as 0x hex, BIT as binary digits,
// spatial values as WKT, NULL as \N: the same forms ImportCSV and the row editor read.
func ExportCSV(ctx context.Context, db *sql.DB, database, table string, out io.Writer) error {
	return ExportCSVWhere(ctx, db, database, table, "", nil, out)
}

// ExportCSVWhere is ExportCSV limited by a condition built from placeholders.
func ExportCSVWhere(ctx context.Context, db *sql.DB, database, table, where string, args []any, out io.Writer) error {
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
	header := make([]string, len(cols))
	for i, c := range cols {
		header[i] = c.Name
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
	bw := bufio.NewWriterSize(out, 64<<10)
	w := csv.NewWriter(bw)
	if err := w.Write(header); err != nil {
		return err
	}
	raw := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	rec := make([]string, len(cols))
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		for i, b := range raw {
			rec[i] = csvCell(cols[i], b)
		}
		if err := w.Write(rec); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return bw.Flush()
}

func csvCell(c schema.Column, b []byte) string {
	if b == nil {
		return NullCSV
	}
	switch c.Kind {
	case "binary":
		return "0x" + hex.EncodeToString(b)
	case "bit":
		var s strings.Builder
		for _, x := range b {
			for i := 7; i >= 0; i-- {
				s.WriteByte('0' + (x>>i)&1)
			}
		}
		if v := strings.TrimLeft(s.String(), "0"); v != "" {
			return v
		}
		return "0"
	}
	return csvSafe(string(b))
}
