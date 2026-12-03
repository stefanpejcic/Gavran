// SPDX-License-Identifier: GPL-3.0-or-later

package browse

import "github.com/stefanpejcic/gavran/internal/dialect"

// Replace builds the UPDATE that replaces text in one column, the statement shown to the user
// with the values written in, and the count of the rows it would change.
// Only rows the replacement changes are touched, so the count is exact and timestamps of the rest stay.
func Replace(t Table, column, find, with string) (run Query, shown string, count Query, err error) {
	c, ok := t.column(column)
	if !ok {
		return run, "", count, bad("unknown column %q", column)
	}
	switch c.Kind {
	case "text", "json", "enum", "set":
	default:
		return run, "", count, bad("column %q does not hold text", column)
	}
	if find == "" {
		return run, "", count, bad("nothing to find")
	}
	q := dialect.QuoteIdent(c.Name)
	expr := "REPLACE(" + q + ", ?, ?)"
	where := " WHERE " + q + " <> " + expr
	run = Query{SQL: "UPDATE " + t.from() + " SET " + q + " = " + expr + where, Args: []any{find, with, find, with}}
	lit := "REPLACE(" + q + ", " + dialect.QuoteString(find) + ", " + dialect.QuoteString(with) + ")"
	shown = "UPDATE " + t.from() + " SET " + q + " = " + lit + " WHERE " + q + " <> " + lit
	count = Query{SQL: "SELECT COUNT(*) FROM " + t.from() + where, Args: []any{find, with}}
	return run, shown, count, nil
}
