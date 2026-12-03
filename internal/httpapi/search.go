// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

type searchHit struct {
	Table string     `json:"table"`
	Count int64      `json:"count"`
	Error *queryFail `json:"error,omitempty"`
}

type queryFail struct {
	Number  uint16 `json:"number,omitempty"`
	Message string `json:"message"`
}

// searchDatabase counts, table by table, the rows where any column contains the text.
// A table that fails, such as a view over a dropped table, is reported and the rest go on.
func (d *dataAPI) searchDatabase(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Term   string   `json:"term"`
		Tables []string `json:"tables"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Term) == "" {
		writeError(w, http.StatusBadRequest, "search.empty")
		return
	}
	db := r.PathValue("db")
	ctx := r.Context()
	tables, err := schema.Tables(ctx, c.db, c.srv, db)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	only := map[string]bool{}
	for _, t := range req.Tables {
		only[t] = true
	}
	out := []searchHit{}
	for _, t := range tables {
		if len(only) > 0 && !only[t.Name] {
			continue
		}
		hit := searchHit{Table: t.Name}
		hit.Count, err = countMatches(ctx, c, db, t.Name, req.Term)
		if ctx.Err() != nil {
			writeQueryError(w, ctx.Err())
			return
		}
		if err != nil {
			hit.Error = &queryFail{Message: "query failed"}
			var me *mysql.MySQLError
			if errors.As(err, &me) {
				hit.Error = &queryFail{Number: me.Number, Message: me.Message}
			}
		}
		if hit.Count > 0 || hit.Error != nil {
			out = append(out, hit)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func countMatches(ctx context.Context, c conn, db, table, term string) (int64, error) {
	cols, err := schema.Columns(ctx, c.db, db, table)
	if err != nil {
		return 0, err
	}
	cond, args := browse.SearchWhere(browse.Table{Columns: cols}, term)
	if cond == "" {
		return 0, nil
	}
	var n int64
	//nolint:gosec // names are quoted by the one quoting helper and the text travels as arguments
	err = c.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+dialect.QuoteIdent(db)+"."+dialect.QuoteIdent(table)+" WHERE "+cond, args...).Scan(&n)
	return n, err
}
