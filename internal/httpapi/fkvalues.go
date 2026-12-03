// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

type fkValue struct {
	Value string  `json:"value"`
	Label *string `json:"label"`
}

const fkValuesLimit = 100

// fkValues offers the values a foreign key column may take, each with a readable label from a
// display column of the referenced table: the one asked for, else its first text column.
func (d *dataAPI) fkValues(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	column := r.URL.Query().Get("column")
	var fk *schema.ForeignKey
	for i := range s.ForeignKeys {
		if len(s.ForeignKeys[i].Columns) == 1 && s.ForeignKeys[i].Columns[0] == column {
			fk = &s.ForeignKeys[i]
		}
	}
	if fk == nil {
		writeError(w, http.StatusNotFound, "browse.no_foreign_key")
		return
	}
	refDB := fk.RefSchema
	if refDB == "" {
		refDB = t.Database
	}
	ctx := r.Context()
	cols, err := schema.Columns(ctx, c.db, refDB, fk.RefTable)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	refCol := fk.RefColumns[0]
	var texts []string
	display := ""
	want := r.URL.Query().Get("display")
	for _, col := range cols {
		if col.Kind != "text" || col.Name == refCol {
			continue
		}
		texts = append(texts, col.Name)
		if col.Name == want || display == "" && want == "" {
			display = col.Name
		}
	}
	key := dialect.QuoteIdent(refCol)
	label := "NULL"
	if display != "" {
		label = "LEFT(" + dialect.QuoteIdent(display) + ", 100)"
	}
	//nolint:gosec // names are quoted by the one quoting helper
	q := "SELECT CAST(" + key + " AS CHAR), " + label + " FROM " + dialect.QuoteIdent(refDB) + "." + dialect.QuoteIdent(fk.RefTable)
	var args []any
	if term := r.URL.Query().Get("q"); term != "" {
		pattern := "%" + dialect.EscapeLike(term) + "%"
		q += " WHERE CAST(" + key + " AS CHAR) LIKE ?"
		args = append(args, pattern)
		if display != "" {
			q += " OR " + dialect.QuoteIdent(display) + " LIKE ?"
			args = append(args, pattern)
		}
	}
	q += " ORDER BY " + key + " LIMIT ?"
	args = append(args, fkValuesLimit)
	//nolint:gosec // names are quoted by the one quoting helper and the text travels as arguments
	rows, err := c.db.QueryContext(ctx, q, args...)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer rows.Close()
	out := []fkValue{}
	for rows.Next() {
		var v fkValue
		if err := rows.Scan(&v.Value, &v.Label); err != nil {
			writeQueryError(w, err)
			return
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"display": display, "columns": texts, "values": out, "limit": fkValuesLimit})
}
