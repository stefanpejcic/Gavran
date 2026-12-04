// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/pg"
	"github.com/stefanpejcic/gavran/internal/schema"
)

type searchHit struct {
	Table  string     `json:"table"`
	Schema string     `json:"schema,omitempty"`
	Count  int64      `json:"count"`
	Error  *queryFail `json:"error,omitempty"`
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
	if c.srv.IsPostgres() {
		d.searchPG(w, r, c, db, req.Term, req.Tables)
		return
	}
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

// searchPG is searchDatabase over every schema of a PostgreSQL database; tables are named schema.table outside public.
func (d *dataAPI) searchPG(w http.ResponseWriter, r *http.Request, c conn, database, term string, onlyTables []string) {
	ctx := r.Context()
	db, err := d.dbFor(ctx, c, database)
	if err != nil {
		writeDBError(w, err)
		return
	}
	tables, err := pg.Tables(ctx, db)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	only := map[string]bool{}
	for _, t := range onlyTables {
		only[t] = true
	}
	out := []searchHit{}
	for _, t := range tables {
		id := t.Name
		if t.Schema != "public" {
			id = t.Schema + "." + t.Name
		}
		if len(only) > 0 && !only[id] {
			continue
		}
		hit := searchHit{Table: t.Name, Schema: t.Schema}
		var cols []schema.Column
		if cols, err = pg.Columns(ctx, db, t.Schema, t.Name); err == nil {
			bt := browse.Table{Schema: t.Schema, Name: t.Name, Columns: cols, Postgres: true}
			if cond, args := browse.SearchWhere(bt, term); cond != "" {
				q := browse.Query{SQL: "SELECT COUNT(*) FROM " + dialect.QuoteIdentPG(t.Schema) + "." + dialect.QuoteIdentPG(t.Name) + " WHERE " + cond, Args: args, Postgres: true}
				//nolint:gosec // names are quoted and the text travels as arguments
				err = db.QueryRowContext(ctx, q.Exec(), q.Args...).Scan(&hit.Count)
			}
		}
		if ctx.Err() != nil {
			writeQueryError(w, ctx.Err())
			return
		}
		if err != nil {
			hit.Error = &queryFail{Message: "query failed"}
			var pe *pgconn.PgError
			if errors.As(err, &pe) {
				hit.Error = &queryFail{Message: pe.Message}
			}
		}
		if hit.Count > 0 || hit.Error != nil {
			out = append(out, hit)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
