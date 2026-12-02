// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// Every structure change can be asked for with preview set, which returns the SQL without running it,
// so the UI shows the exact statement before the user confirms.

type ddlResponse struct {
	SQL string `json:"sql"`
}

func writeDDLError(w http.ResponseWriter, err error) {
	if errors.Is(err, ddl.ErrInvalid) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ddl.invalid", "message": strings.TrimPrefix(err.Error(), ddl.ErrInvalid.Error()+": ")})
		return
	}
	writeQueryError(w, err)
}

// runDDL runs statements in order, or only returns them for a preview.
func (d *dataAPI) runDDL(w http.ResponseWriter, r *http.Request, c conn, stmts []string, preview bool, code int) {
	out := ddlResponse{SQL: strings.Join(stmts, ";\n")}
	if len(stmts) > 1 {
		out.SQL += ";"
	}
	if preview {
		writeJSON(w, http.StatusOK, out)
		return
	}
	for _, s := range stmts {
		//nolint:gosec // statements come from the ddl package, which validates and quotes every part
		if _, err := c.db.ExecContext(r.Context(), s); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	writeJSON(w, code, out)
}

type createTableRequest struct {
	Name        string           `json:"name"`
	Columns     []ddl.Column     `json:"columns"`
	Indexes     []ddl.Index      `json:"indexes"`
	ForeignKeys []ddl.ForeignKey `json:"foreignKeys"`
	Options     ddl.Options      `json:"options"`
	Preview     bool             `json:"preview"`
}

func (d *dataAPI) createTable(w http.ResponseWriter, r *http.Request, c conn) {
	var req createTableRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	s, err := ddl.CreateTable(r.PathValue("db"), req.Name, req.Columns, req.Indexes, req.ForeignKeys, req.Options)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusCreated)
}

func (d *dataAPI) alterTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req struct {
		Ops     []ddl.Op `json:"ops"`
		Preview bool     `json:"preview"`
	}
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	s, err := ddl.AlterTable(t.Database, t.Name, req.Ops)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusOK)
}

type moveRequest struct {
	Database string `json:"database"`
	Name     string `json:"name"`
	Data     bool   `json:"data"`
	Preview  bool   `json:"preview"`
}

func (d *dataAPI) renameTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req moveRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	s, err := ddl.RenameTable(t.Database, t.Name, req.Database, req.Name)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusOK)
}

func (d *dataAPI) copyTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req moveRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.View {
		writeError(w, http.StatusConflict, "ddl.view")
		return
	}
	var cols []string
	for _, col := range s.Columns {
		if !col.Generated {
			cols = append(cols, col.Name)
		}
	}
	stmts, err := ddl.CopyTable(t.Database, t.Name, req.Database, req.Name, req.Data, cols)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, stmts, req.Preview, http.StatusCreated)
}

func (d *dataAPI) truncateTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req struct {
		Preview bool `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.View {
		writeError(w, http.StatusConflict, "ddl.view")
		return
	}
	q, err := ddl.TruncateTable(t.Database, t.Name)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{q}, req.Preview, http.StatusOK)
}

func (d *dataAPI) dropTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req struct {
		Preview bool `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	q, err := ddl.DropTable(t.Database, t.Name, s.View)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{q}, req.Preview, http.StatusOK)
}

type editableStructure struct {
	structure
	Definitions []ddl.Column        `json:"definitions"`
	Options     schema.TableOptions `json:"options"`
}

// structure answers with the table's parts and, for editing, each column as a definition.
func (d *dataAPI) structure(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	out := editableStructure{structure: s, Definitions: make([]ddl.Column, len(s.Columns))}
	for i, col := range s.Columns {
		out.Definitions[i] = ddl.FromSchema(col, c.srv.Flavor == dialect.MariaDB)
	}
	o, err := schema.Options(r.Context(), c.db, t.Database, t.Name)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	out.Options = o
	writeJSON(w, http.StatusOK, out)
}

func (d *dataAPI) engines(w http.ResponseWriter, r *http.Request, c conn) {
	list, err := schema.Engines(r.Context(), c.db)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (d *dataAPI) ddlRoutes(mux *http.ServeMux) {
	base := "/api/databases/{db}/tables/{table}"
	mux.HandleFunc("POST /api/databases/{db}/tables", d.withDB(d.createTable))
	mux.HandleFunc("POST "+base+"/alter", d.withTable(d.alterTable))
	mux.HandleFunc("POST "+base+"/rename", d.withTable(d.renameTable))
	mux.HandleFunc("POST "+base+"/copy", d.withTable(d.copyTable))
	mux.HandleFunc("POST "+base+"/truncate", d.withTable(d.truncateTable))
	mux.HandleFunc("POST "+base+"/drop", d.withTable(d.dropTable))
	mux.HandleFunc("GET /api/engines", d.withDB(d.engines))
}
