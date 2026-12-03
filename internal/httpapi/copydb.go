// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/dump"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// copyDatabase copies a database into a new one, or with rename set moves it there.
// MySQL has no RENAME DATABASE, so the copy is a dump of the source played into the target,
// and a rename drops the source only after every statement of the copy succeeded.
func (d *dataAPI) copyDatabase(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Name    string `json:"name"`
		Data    bool   `json:"data"`
		Rename  bool   `json:"rename"`
		Preview bool   `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	src := r.PathValue("db")
	ctx := r.Context()
	var collation string
	if err := c.db.QueryRowContext(ctx, "SELECT DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?", src).Scan(&collation); err != nil {
		writeQueryError(w, err)
		return
	}
	create, err := schema.CreateDatabaseSQL(req.Name, collation)
	if err != nil || req.Name == src {
		writeError(w, http.StatusBadRequest, "db.invalid_name")
		return
	}
	drop, _ := schema.DropDatabaseSQL(src)
	what := "-- every table, view, trigger, routine and event of " + dialect.QuoteIdent(src)
	if !req.Data {
		what += ", without rows"
	}
	stmts := []string{create, what}
	if req.Rename {
		stmts = append(stmts, drop)
	}
	shown := strings.Join(stmts, ";\n")
	if req.Preview {
		writeJSON(w, http.StatusOK, ddlResponse{SQL: shown})
		return
	}
	//nolint:gosec // built by schema.CreateDatabaseSQL, which checks and quotes the name
	if _, err := c.db.ExecContext(ctx, create); err != nil {
		writeQueryError(w, err)
		return
	}
	p, err := d.pipeDump(ctx, c, src, req.Name, req.Data)
	if err != nil {
		// a half copy is no use to anyone, and the source is untouched
		undo, _ := schema.DropDatabaseSQL(req.Name)
		//nolint:gosec // built by schema.DropDatabaseSQL, which checks and quotes the name
		_, _ = c.db.ExecContext(context.WithoutCancel(ctx), undo)
		var f *dump.Failure
		if errors.As(err, &f) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "db.copy_failed", "message": f.Message, "number": f.Number, "statement": f.Statement})
			return
		}
		writeQueryError(w, err)
		return
	}
	if req.Rename {
		//nolint:gosec // built by schema.DropDatabaseSQL, which checks and quotes the name
		if _, err := c.db.ExecContext(ctx, drop); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"sql": shown, "statements": p.Statements})
}

// pipeDump plays an SQL export of src into dst as it is written, so nothing is held in memory.
func (d *dataAPI) pipeDump(ctx context.Context, c conn, src, dst string, data bool) (dump.Progress, error) {
	pr, pw := io.Pipe()
	go func() {
		err := dump.ExportSQL(ctx, c.db, c.srv, dump.Options{Database: src, Structure: true, Data: data, Routines: true, Version: d.o.Version}, pw)
		_ = pw.CloseWithError(err)
	}()
	p, err := dump.ImportSQL(ctx, c.db, dst, pr, d.o.QueryTimeout, func(dump.Progress) {})
	// the export stops at the next write once the reader is gone
	_ = pr.CloseWithError(io.ErrClosedPipe)
	return p, err
}
