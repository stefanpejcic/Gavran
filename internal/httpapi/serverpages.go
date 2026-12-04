// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// serverListing answers one of the server's own lists: processes, variables, status counters,
// character sets, collations, engines, plugins, binary logs and replication state.
func (d *dataAPI) serverListing(w http.ResponseWriter, r *http.Request, c conn) {
	stmt, err := schema.ShowStatement(c.srv, r.PathValue("what"))
	if errors.Is(err, schema.ErrUnknownListing) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	list, err := schema.Show(r.Context(), c.db, stmt)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sql": stmt, "columns": list.Columns, "rows": list.Rows})
}

// killProcess ends a connection, or with query set only its running statement.
// Without the PROCESS or CONNECTION_ADMIN privilege the server only lets users end their own.
func (d *dataAPI) killProcess(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Query bool `json:"query"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	if c.srv.IsPostgres() {
		// cancel stops the running statement, terminate ends the session; false means no such session
		fn := "pg_terminate_backend"
		if req.Query {
			fn = "pg_cancel_backend"
		}
		stmt := "SELECT " + fn + "(" + strconv.FormatUint(id, 10) + ")"
		var done bool
		//nolint:gosec // the id is a parsed number
		if err := c.db.QueryRowContext(r.Context(), stmt).Scan(&done); err != nil {
			writeQueryError(w, err)
			return
		}
		if !done {
			writeError(w, http.StatusNotFound, "server.no_process")
			return
		}
		writeJSON(w, http.StatusOK, ddlResponse{SQL: stmt})
		return
	}
	verb := "KILL CONNECTION "
	if req.Query {
		verb = "KILL QUERY "
	}
	//nolint:gosec // the id is a parsed number
	stmt := verb + strconv.FormatUint(id, 10)
	//nolint:gosec // the id is a parsed number
	if _, err := c.db.ExecContext(r.Context(), stmt); err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ddlResponse{SQL: stmt})
}

const binlogPage = 200

// binlogEvents pages through one binary log; the file must be one the server lists.
func (d *dataAPI) binlogEvents(w http.ResponseWriter, r *http.Request, c conn) {
	file := r.URL.Query().Get("file")
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	logs, err := schema.Show(r.Context(), c.db, "SHOW BINARY LOGS")
	if err != nil {
		writeQueryError(w, err)
		return
	}
	known := false
	for _, row := range logs.Rows {
		known = known || row[0] != nil && *row[0] == file
	}
	if !known {
		writeError(w, http.StatusNotFound, "server.no_binlog")
		return
	}
	stmt := "SHOW BINLOG EVENTS IN " + dialect.QuoteString(file) + " LIMIT " + strconv.Itoa(offset) + ", " + strconv.Itoa(binlogPage)
	list, err := schema.Show(r.Context(), c.db, stmt)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sql": stmt, "columns": list.Columns, "rows": list.Rows, "limit": binlogPage})
}

func (d *dataAPI) serverPageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/server/show/{what}", d.withDB(d.serverListing))
	mux.HandleFunc("POST /api/server/processes/{id}/kill", d.withDB(d.killProcess))
	mux.HandleFunc("GET /api/server/binlog", d.withDB(d.binlogEvents))
}
