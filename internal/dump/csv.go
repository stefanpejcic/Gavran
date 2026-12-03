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
// spatial values as WKT, NULL as \N: the same forms ImportTable and the row editor read.
func ExportCSV(ctx context.Context, db *sql.DB, database, table string, out io.Writer) error {
	return ExportCSVWhere(ctx, db, database, table, "", nil, out)
}

// ExportCSVWhere is ExportCSV limited by a condition built from placeholders.
func ExportCSVWhere(ctx context.Context, db *sql.DB, database, table, where string, args []any, out io.Writer) error {
	return ExportTable(ctx, db, database, table, where, args, "csv", out)
}

type csvSink struct {
	bw  *bufio.Writer
	w   *csv.Writer
	rec []string
}

func (s *csvSink) header(cols []schema.Column) error {
	s.rec = make([]string, len(cols))
	for i, c := range cols {
		s.rec[i] = c.Name
	}
	return s.w.Write(s.rec)
}

func (s *csvSink) row(cols []schema.Column, raw []sql.RawBytes) error {
	for i, b := range raw {
		s.rec[i] = csvCell(cols[i], b)
	}
	return s.w.Write(s.rec)
}

func (s *csvSink) close() error {
	s.w.Flush()
	if err := s.w.Error(); err != nil {
		return err
	}
	return s.bw.Flush()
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
