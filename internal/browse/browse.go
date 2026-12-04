// SPDX-License-Identifier: GPL-3.0-or-later

// Package browse builds paged, sorted and filtered SELECTs and row changes addressed by key, values always as placeholders.
package browse

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// Preview sizes: the grid never pulls whole BLOBs or huge texts.
const (
	BinaryPreview = 64
	TextPreview   = 1000
)

// ErrBadRequest covers unknown columns, operators and malformed values.
var ErrBadRequest = errors.New("browse: bad request")

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, fmt.Sprintf(format, a...))
}

// Filter narrows rows on one column.
type Filter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

// Sort orders rows by one column.
type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

// Request is one page of a table.
type Request struct {
	Offset  int      `json:"offset"`
	Limit   int      `json:"limit"`
	Sort    *Sort    `json:"sort"`
	Filters []Filter `json:"filters"`
	// Search matches rows where any column contains the text, like a find across the table
	Search string `json:"search"`
}

// Table is what a query needs to know about the table.
type Table struct {
	Database string
	// Schema and Postgres describe a PostgreSQL table: its schema, and SQL written in its dialect
	Schema   string
	Postgres bool
	Name     string
	Columns  []schema.Column
	// Key is the row key from schema.RowKey; nil for read-only tables
	Key []string
}

func (t Table) from() string {
	if t.Postgres {
		return t.q(t.Schema) + "." + t.q(t.Name)
	}
	return dialect.QuoteIdent(t.Database) + "." + dialect.QuoteIdent(t.Name)
}

// q quotes a name in the table's dialect.
func (t Table) q(name string) string {
	if t.Postgres {
		return dialect.QuoteIdentPG(name)
	}
	return dialect.QuoteIdent(name)
}

// text is a column as text, for LIKE: PostgreSQL will not match a uuid or an array against a pattern without it.
func (t Table) text(c schema.Column, q string) string {
	if t.Postgres {
		return "CAST(" + q + " AS text)"
	}
	if c.Kind == "text" || c.Kind == "enum" || c.Kind == "set" {
		return q
	}
	return "CAST(" + q + " AS CHAR)"
}

// query marks a statement with the table's dialect.
func (t Table) query(q Query) Query {
	q.Postgres = t.Postgres
	return q
}

func (t Table) column(name string) (schema.Column, bool) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return schema.Column{}, false
}

func (t Table) isKey(name string) bool { return slices.Contains(t.Key, name) }

func longText(c schema.Column) bool {
	switch strings.ToLower(c.DataType) {
	case "text", "mediumtext", "longtext", "json":
		return true
	}
	return false
}

// field is one expression in the SELECT list; length fields follow their value field.
type field struct {
	expr   string
	column int
	length bool
}

func (t Table) fields() []field {
	var out []field
	for i, c := range t.Columns {
		q := t.q(c.Name)
		switch {
		case c.Kind == "binary" && !t.isKey(c.Name):
			out = append(out, field{expr: fmt.Sprintf("SUBSTRING(%s, 1, %d)", q, BinaryPreview), column: i},
				field{expr: "OCTET_LENGTH(" + q + ")", column: i, length: true})
		case longText(c):
			out = append(out, field{expr: fmt.Sprintf("LEFT(%s, %d)", q, TextPreview), column: i},
				field{expr: "CHAR_LENGTH(" + q + ")", column: i, length: true})
		case c.Kind == "spatial":
			out = append(out, field{expr: "ST_AsText(" + q + ")", column: i})
		default:
			out = append(out, field{expr: q, column: i})
		}
	}
	return out
}

// Query is a statement with its arguments.
type Query struct {
	SQL  string
	Args []any
	// Postgres makes Exec number the placeholders and Display quote the PostgreSQL way
	Postgres bool
}

// Exec is the statement to run: the SQL as built, with PostgreSQL's numbered placeholders where needed.
func (q Query) Exec() string {
	if q.Postgres {
		return dialect.Dollar(q.SQL)
	}
	return q.SQL
}

// Page holds the select for rows and the count for the pager.
type Page struct {
	Rows   Query
	Count  Query
	fields []field
}

var filterOps = map[string]string{"eq": "=", "ne": "<>", "lt": "<", "gt": ">", "le": "<=", "ge": ">="}

func (t Table) where(filters []Filter) (string, []any, error) {
	var conds []string
	var args []any
	for _, f := range filters {
		c, ok := t.column(f.Column)
		if !ok {
			return "", nil, bad("unknown column %q", f.Column)
		}
		q := t.q(c.Name)
		if c.Kind == "spatial" {
			q = "ST_AsText(" + q + ")"
		}
		switch f.Op {
		case "null":
			conds = append(conds, q+" IS NULL")
		case "not_null":
			conds = append(conds, q+" IS NOT NULL")
		case "contains", "not_contains", "starts", "ends", "like", "not_like":
			pattern := f.Value
			switch f.Op {
			case "contains", "not_contains":
				pattern = "%" + dialect.EscapeLike(f.Value) + "%"
			case "starts":
				pattern = dialect.EscapeLike(f.Value) + "%"
			case "ends":
				pattern = "%" + dialect.EscapeLike(f.Value)
			}
			op := " LIKE ?"
			if strings.HasPrefix(f.Op, "not_") {
				op = " NOT LIKE ?"
			}
			if t.Postgres {
				q = "CAST(" + q + " AS text)"
			}
			conds = append(conds, q+op)
			args = append(args, pattern)
		default:
			sym, ok := filterOps[f.Op]
			if !ok {
				return "", nil, bad("unknown operator %q", f.Op)
			}
			v, ph, err := writeValue(c, f.Value)
			if err != nil {
				return "", nil, err
			}
			conds = append(conds, q+" "+sym+" "+ph)
			args = append(args, v)
		}
	}
	if len(conds) == 0 {
		return "", nil, nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args, nil
}

// SearchWhere matches rows where any searchable column contains term; binary and spatial
// columns are left out. It returns "" when the table has no column to search.
func SearchWhere(t Table, term string) (string, []any) {
	pattern := "%" + dialect.EscapeLike(term) + "%"
	var conds []string
	var args []any
	for _, c := range t.Columns {
		q := t.q(c.Name)
		switch c.Kind {
		case "binary", "spatial":
			continue
		}
		// numbers, dates and JSON compare as their text, the way they are shown; PostgreSQL's LIKE
		// minds case where MySQL's usual collations do not, so it searches with ILIKE
		op := " LIKE ?"
		if t.Postgres {
			op = " ILIKE ?"
		}
		conds = append(conds, t.text(c, q)+op)
		args = append(args, pattern)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return "(" + strings.Join(conds, " OR ") + ")", args
}

// BuildPage turns a request into SQL; limit is clamped to 1..maxRows.
func BuildPage(t Table, req Request, maxRows int) (Page, error) {
	if req.Limit <= 0 || req.Limit > maxRows {
		req.Limit = maxRows
	}
	if req.Offset < 0 {
		req.Offset = 0
	}
	where, args, err := t.where(req.Filters)
	if err != nil {
		return Page{}, err
	}
	if req.Search != "" {
		cond, sargs := SearchWhere(t, req.Search)
		if cond == "" {
			// nothing to search in, so nothing matches
			cond = "FALSE"
		}
		if where == "" {
			where = " WHERE " + cond
		} else {
			where += " AND " + cond
		}
		args = append(args, sargs...)
	}
	fs := t.fields()
	exprs := make([]string, len(fs))
	for i, f := range fs {
		exprs[i] = f.expr
	}
	var order []string
	if req.Sort != nil {
		c, ok := t.column(req.Sort.Column)
		if !ok {
			return Page{}, bad("unknown sort column %q", req.Sort.Column)
		}
		dir := " ASC"
		if req.Sort.Desc {
			dir = " DESC"
		}
		order = append(order, t.q(c.Name)+dir)
	}
	// the key breaks ties, so paging does not skip or repeat rows
	for _, k := range t.Key {
		if req.Sort == nil || req.Sort.Column != k {
			order = append(order, t.q(k))
		}
	}
	q := "SELECT " + strings.Join(exprs, ", ") + " FROM " + t.from() + where
	if len(order) > 0 {
		q += " ORDER BY " + strings.Join(order, ", ")
	}
	q += " LIMIT ? OFFSET ?"
	return Page{
		Rows:   t.query(Query{SQL: q, Args: append(slices.Clone(args), req.Limit, req.Offset)}),
		Count:  t.query(Query{SQL: "SELECT COUNT(*) FROM " + t.from() + where, Args: args}),
		fields: fs,
	}, nil
}

// BinaryCell previews a binary value; Hex holds at most BinaryPreview bytes.
type BinaryCell struct {
	Hex  string `json:"hex"`
	Size int64  `json:"size"`
}

// TextCell is a text value cut for the grid; Length is the full length in characters.
type TextCell struct {
	Text   string `json:"text"`
	Length int64  `json:"length"`
}

var bitWidthRe = regexp.MustCompile(`^bit\((\d+)\)`)

// formatBit shows BIT values as binary digits, padded to the column width.
func formatBit(c schema.Column, raw []byte) string {
	n := new(big.Int).SetBytes(raw)
	s := n.Text(2)
	if m := bitWidthRe.FindStringSubmatch(strings.ToLower(c.Type)); m != nil {
		if w, _ := strconv.Atoi(m[1]); len(s) < w {
			s = strings.Repeat("0", w-len(s)) + s
		}
	}
	return s
}

// Scan reads one result row into JSON cells and the row's key values.
func (p Page) Scan(t Table, rows *sql.Rows) (cells []any, key []any, err error) {
	raw := make([]sql.RawBytes, len(p.fields))
	ptrs := make([]any, len(raw))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, nil, err
	}
	cells = make([]any, len(t.Columns))
	for i, f := range p.fields {
		c := t.Columns[f.column]
		b := raw[i]
		if f.length {
			if b == nil {
				continue
			}
			n, _ := strconv.ParseInt(string(b), 10, 64)
			switch cell := cells[f.column].(type) {
			case BinaryCell:
				cell.Size = n
				cells[f.column] = cell
			case string:
				if n > int64(len([]rune(cell))) {
					cells[f.column] = TextCell{Text: cell, Length: n}
				}
			}
			continue
		}
		if b == nil {
			cells[f.column] = nil
			continue
		}
		switch c.Kind {
		case "binary":
			// PostgreSQL sends bytea as text, \x and hex digits
			if t.Postgres && len(b) >= 2 && b[0] == '\\' && b[1] == 'x' {
				if d, err := hex.DecodeString(string(b[2:])); err == nil {
					b = d
				}
			}
			cells[f.column] = BinaryCell{Hex: hex.EncodeToString(b), Size: int64(len(b))}
		case "bit":
			cells[f.column] = formatBit(c, b)
		default:
			// every number travels as text, so BIGINT and DECIMAL keep all their digits
			cells[f.column] = string(b)
		}
	}
	if t.Key != nil {
		key = make([]any, len(t.Key))
		for i, k := range t.Key {
			for j, c := range t.Columns {
				if c.Name == k {
					key[i] = cells[j]
				}
			}
		}
	}
	return cells, key, nil
}

// writeValue converts a value from the client for column c, with the placeholder expression it needs.
func writeValue(c schema.Column, v any) (any, string, error) {
	if v == nil {
		return nil, "?", nil
	}
	switch c.Kind {
	case "binary":
		var s string
		switch x := v.(type) {
		case string:
			s = x
		case map[string]any:
			// a key echoed back from a BinaryCell
			s, _ = x["hex"].(string)
		}
		b, err := hex.DecodeString(strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X"))
		if err != nil {
			return nil, "", bad("column %q takes hexadecimal", c.Name)
		}
		return b, "?", nil
	case "bit":
		s, ok := v.(string)
		n, okn := new(big.Int).SetString(strings.TrimPrefix(s, "b"), 2)
		if !ok || !okn || n.BitLen() > 64 {
			return nil, "", bad("column %q takes binary digits", c.Name)
		}
		return n.Uint64(), "?", nil
	case "spatial":
		s, ok := v.(string)
		if !ok {
			return nil, "", bad("column %q takes WKT", c.Name)
		}
		return s, "ST_GeomFromText(?)", nil
	}
	switch x := v.(type) {
	case string:
		// a YEAR given as the string '0000' would be stored as 2000; as a number it stays 0
		if strings.EqualFold(c.DataType, "year") {
			if n, err := strconv.Atoi(x); err == nil {
				return n, "?", nil
			}
		}
		return x, "?", nil
	case bool:
		return strconv.FormatBool(x), "?", nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), "?", nil
	}
	return nil, "", bad("unsupported value for column %q", c.Name)
}
