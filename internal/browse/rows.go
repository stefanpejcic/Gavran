// SPDX-License-Identifier: GPL-3.0-or-later

package browse

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// ErrReadOnly means the table has no usable key, so a change could hit several rows.
var ErrReadOnly = fmt.Errorf("%w: table has no primary or unique key", ErrBadRequest)

// sortedColumns returns the value map's columns in table order, so statements are stable.
func (t Table) sortedColumns(values map[string]any) ([]string, error) {
	pos := map[string]int{}
	for i, c := range t.Columns {
		pos[c.Name] = i
	}
	names := make([]string, 0, len(values))
	for name := range values {
		c, ok := t.column(name)
		if !ok {
			return nil, bad("unknown column %q", name)
		}
		if c.Generated {
			return nil, bad("column %q is generated", name)
		}
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return pos[names[i]] < pos[names[j]] })
	return names, nil
}

func (t Table) keyWhere(key []any) (string, []any, error) {
	if t.Key == nil {
		return "", nil, ErrReadOnly
	}
	if len(key) != len(t.Key) {
		return "", nil, bad("key needs %d values", len(t.Key))
	}
	conds := make([]string, len(t.Key))
	args := make([]any, len(t.Key))
	for i, k := range t.Key {
		c, _ := t.column(k)
		if key[i] == nil {
			return "", nil, bad("key value for %q is missing", k)
		}
		v, ph, err := writeValue(c, key[i])
		if err != nil {
			return "", nil, err
		}
		conds[i] = t.q(k) + " = " + ph
		args[i] = v
	}
	return strings.Join(conds, " AND "), args, nil
}

// BuildInsert inserts one row; columns left out take their defaults.
func BuildInsert(t Table, values map[string]any) (Query, error) {
	names, err := t.sortedColumns(values)
	if err != nil {
		return Query{}, err
	}
	if len(names) == 0 {
		if t.Postgres {
			return t.query(Query{SQL: "INSERT INTO " + t.from() + " DEFAULT VALUES"}), nil
		}
		return Query{SQL: "INSERT INTO " + t.from() + " () VALUES ()"}, nil
	}
	cols := make([]string, len(names))
	phs := make([]string, len(names))
	args := make([]any, len(names))
	for i, name := range names {
		c, _ := t.column(name)
		v, ph, err := writeValue(c, values[name])
		if err != nil {
			return Query{}, err
		}
		cols[i], phs[i], args[i] = t.q(name), ph, v
	}
	return t.query(Query{
		SQL:  "INSERT INTO " + t.from() + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(phs, ", ") + ")",
		Args: args,
	}), nil
}

// BuildUpdate changes one row found by its key.
func BuildUpdate(t Table, key []any, values map[string]any) (Query, error) {
	names, err := t.sortedColumns(values)
	if err != nil {
		return Query{}, err
	}
	if len(names) == 0 {
		return Query{}, bad("nothing to change")
	}
	where, wargs, err := t.keyWhere(key)
	if err != nil {
		return Query{}, err
	}
	sets := make([]string, len(names))
	args := make([]any, 0, len(names)+len(wargs))
	for i, name := range names {
		c, _ := t.column(name)
		v, ph, err := writeValue(c, values[name])
		if err != nil {
			return Query{}, err
		}
		sets[i] = t.q(name) + " = " + ph
		args = append(args, v)
	}
	return t.query(Query{
		SQL:  "UPDATE " + t.from() + " SET " + strings.Join(sets, ", ") + " WHERE " + where + t.limit1(),
		Args: append(args, wargs...),
	}), nil
}

// BuildDelete removes one row found by its key.
func BuildDelete(t Table, key []any) (Query, error) {
	where, args, err := t.keyWhere(key)
	if err != nil {
		return Query{}, err
	}
	return t.query(Query{SQL: "DELETE FROM " + t.from() + " WHERE " + where + t.limit1(), Args: args}), nil
}

// limit1 caps a change to one row on MySQL; PostgreSQL has no LIMIT on UPDATE and DELETE, and the key is unique anyway.
func (t Table) limit1() string {
	if t.Postgres {
		return ""
	}
	return " LIMIT 1"
}

// Display fills the placeholders in for people to read and copy; it is never what runs.
func (q Query) Display() string {
	var b strings.Builder
	i := 0
	inQuote := byte(0)
	for j := 0; j < len(q.SQL); j++ {
		ch := q.SQL[j]
		switch {
		case inQuote != 0:
			if ch == inQuote {
				inQuote = 0
			}
		case ch == '`' || ch == '\'' || ch == '"' && q.Postgres:
			inQuote = ch
		case ch == '?' && i < len(q.Args):
			if q.Postgres {
				b.WriteString(literalPG(q.Args[i]))
			} else {
				b.WriteString(literal(q.Args[i]))
			}
			i++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func literalPG(v any) string {
	switch x := v.(type) {
	case []byte:
		return "'\\x" + hex.EncodeToString(x) + "'::bytea"
	case string:
		return dialect.QuotePG(x)
	case nil, int, uint64:
		return literal(v)
	}
	return dialect.QuotePG(fmt.Sprint(v))
}

func literal(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		if len(x) == 0 {
			return "''"
		}
		return "0x" + strings.ToUpper(hex.EncodeToString(x))
	case int:
		return strconv.Itoa(x)
	case uint64:
		return strconv.FormatUint(x, 10)
	case string:
		return dialect.QuoteString(x)
	}
	return dialect.QuoteString(fmt.Sprint(v))
}

// BuildValue reads one full cell found by the row key, for downloads.
func BuildValue(t Table, key []any, column string) (Query, error) {
	c, ok := t.column(column)
	if !ok {
		return Query{}, bad("unknown column %q", column)
	}
	where, args, err := t.keyWhere(key)
	if err != nil {
		return Query{}, err
	}
	expr := t.q(c.Name)
	if c.Kind == "spatial" {
		expr = "ST_AsText(" + expr + ")"
	}
	return t.query(Query{SQL: "SELECT " + expr + " FROM " + t.from() + " WHERE " + where + " LIMIT 1", Args: args}), nil
}

// KeysWhere matches any of the given rows by key, for exporting a selection.
func KeysWhere(t Table, keys [][]any) (string, []any, error) {
	if len(keys) == 0 {
		return "", nil, bad("no rows selected")
	}
	parts := make([]string, len(keys))
	var args []any
	for i, k := range keys {
		w, a, err := t.keyWhere(k)
		if err != nil {
			return "", nil, err
		}
		parts[i] = "(" + w + ")"
		args = append(args, a...)
	}
	return strings.Join(parts, " OR "), args, nil
}
