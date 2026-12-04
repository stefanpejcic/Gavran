// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/pg"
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
	d.runDDLIn(w, r, c, "", stmts, preview, code)
}

// runDDLIn is runDDL with database selected first, for statements holding SQL the user wrote,
// such as a view's SELECT, where table names without a database mean that one.
func (d *dataAPI) runDDLIn(w http.ResponseWriter, r *http.Request, c conn, database string, stmts []string, preview bool, code int) {
	out := ddlResponse{SQL: strings.Join(stmts, ";\n")}
	if len(stmts) > 1 {
		out.SQL += ";"
	}
	if preview {
		writeJSON(w, http.StatusOK, out)
		return
	}
	cn, err := c.db.Conn(r.Context())
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer cn.Close()
	if database != "" {
		//nolint:gosec // the name is quoted by the one quoting helper
		if _, err := cn.ExecContext(r.Context(), "USE "+dialect.QuoteIdent(database)); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	// PostgreSQL changes structure in a transaction, so a failed step leaves nothing half done
	pgTx := c.srv.IsPostgres() && len(stmts) > 1
	if pgTx {
		if _, err := cn.ExecContext(r.Context(), "BEGIN"); err != nil {
			writeQueryError(w, err)
			return
		}
		defer func() { _, _ = cn.ExecContext(context.WithoutCancel(r.Context()), "ROLLBACK") }()
	}
	for _, s := range stmts {
		//nolint:gosec // statements come from the ddl package, which validates and quotes every part
		if _, err := cn.ExecContext(r.Context(), s); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	if pgTx {
		if _, err := cn.ExecContext(r.Context(), "COMMIT"); err != nil {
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
	if c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), c, r.PathValue("db"))
		if err != nil {
			writeDBError(w, err)
			return
		}
		c.db = db
		stmts, err := ddl.PGCreateTable(tableSchema(r), req.Name, req.Columns, req.Indexes, req.ForeignKeys, req.Options.Comment)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, stmts, req.Preview, http.StatusCreated)
		return
	}
	s, err := ddl.CreateTable(r.PathValue("db"), req.Name, req.Columns, req.Indexes, req.ForeignKeys, req.Options)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusCreated)
}

func (d *dataAPI) alterTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, st structure) {
	var req struct {
		Ops     []ddl.Op `json:"ops"`
		Preview bool     `json:"preview"`
	}
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	if t.Postgres {
		old := map[string]ddl.Column{}
		for _, col := range st.Columns {
			old[col.Name] = ddl.FromPG(col)
		}
		stmts, err := ddl.PGAlterTable(t.Schema, t.Name, req.Ops, old, st.constraints)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, stmts, req.Preview, http.StatusOK)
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
	// Schema is where a PostgreSQL table goes; it cannot move to another database
	Schema  string `json:"schema"`
	Data    bool   `json:"data"`
	Preview bool   `json:"preview"`
}

func (d *dataAPI) renameTable(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req moveRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if t.Postgres {
		if !samePGDatabase(w, t, req) {
			return
		}
		stmts, err := ddl.PGRenameTable(t.Schema, t.Name, req.Schema, req.Name)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, stmts, req.Preview, http.StatusOK)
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
	if t.Postgres {
		if !samePGDatabase(w, t, req) {
			return
		}
		stmts, err := ddl.PGCopyTable(t.Schema, t.Name, req.Schema, req.Name, req.Data, cols)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, stmts, req.Preview, http.StatusCreated)
		return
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
	if t.Postgres {
		stmts, err := ddl.PGTruncateTable(t.Schema, t.Name)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, stmts, req.Preview, http.StatusOK)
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
	if t.Postgres {
		stmts, err := ddl.PGDropTable(t.Schema, t.Name, s.Kind)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, stmts, req.Preview, http.StatusOK)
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

// samePGDatabase refuses moving or copying a PostgreSQL table to another database, which takes an export.
func samePGDatabase(w http.ResponseWriter, t browse.Table, req moveRequest) bool {
	if req.Database != "" && req.Database != t.Database {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ddl.invalid", "message": "a PostgreSQL table can move to another schema, not to another database"})
		return false
	}
	return true
}

// structure answers with the table's parts and, for editing, each column as a definition.
func (d *dataAPI) structure(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	if t.Postgres {
		out := editableStructure{structure: s, Definitions: make([]ddl.Column, len(s.Columns)), Options: schema.TableOptions{Comment: s.comment}}
		for i, col := range s.Columns {
			out.Definitions[i] = ddl.FromPG(col)
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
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

type viewRequest struct {
	ddl.View
	// Schema is where a new PostgreSQL view goes; public if empty
	Schema  string `json:"schema"`
	Preview bool   `json:"preview"`
}

func (d *dataAPI) createView(w http.ResponseWriter, r *http.Request, c conn) {
	var req viewRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	if c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), c, r.PathValue("db"))
		if err != nil {
			writeDBError(w, err)
			return
		}
		c.db = db
		nsp := req.Schema
		if nsp == "" {
			nsp = "public"
		}
		s, err := ddl.PGViewSQL(nsp, req.View, false)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusCreated)
		return
	}
	s, err := ddl.ViewSQL(r.PathValue("db"), req.View, false)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDLIn(w, r, c, r.PathValue("db"), []string{s}, req.Preview, http.StatusCreated)
}

func (d *dataAPI) view(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	if !s.View {
		writeError(w, http.StatusConflict, "ddl.not_view")
		return
	}
	if t.Postgres {
		v, err := pg.View(r.Context(), c.db, t.Schema, t.Name)
		if err != nil {
			writeQueryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
		return
	}
	v, err := schema.View(r.Context(), c.db, t.Database, t.Name)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// replaceView changes a view in place, so grants on it and the views built on it stay.
func (d *dataAPI) replaceView(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req viewRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	if !s.View {
		writeError(w, http.StatusConflict, "ddl.not_view")
		return
	}
	req.Name = t.Name
	if t.Postgres {
		// a materialized view holds rows and is defined anew by dropping it
		if s.Kind == "m" {
			writeError(w, http.StatusConflict, "ddl.not_view")
			return
		}
		q, err := ddl.PGViewSQL(t.Schema, req.View, true)
		if err != nil {
			writeDDLError(w, err)
			return
		}
		d.runDDL(w, r, c, []string{q}, req.Preview, http.StatusOK)
		return
	}
	q, err := ddl.ViewSQL(t.Database, req.View, true)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDLIn(w, r, c, t.Database, []string{q}, req.Preview, http.StatusOK)
}

func (d *dataAPI) ddlRoutes(mux *http.ServeMux) {
	base := "/api/databases/{db}/tables/{table}"
	mux.HandleFunc("POST /api/databases/{db}/tables", d.withDB(d.createTable))
	mux.HandleFunc("POST "+base+"/alter", d.withTable(d.alterTable))
	mux.HandleFunc("POST "+base+"/rename", d.withTable(d.renameTable))
	mux.HandleFunc("POST "+base+"/copy", d.withTable(d.copyTable))
	mux.HandleFunc("POST "+base+"/truncate", d.withTable(d.truncateTable))
	mux.HandleFunc("POST "+base+"/drop", d.withTable(d.dropTable))
	mux.HandleFunc("GET "+base+"/partitions", d.withTable(d.partitions))
	mux.HandleFunc("POST "+base+"/partitions/{op}", d.withTable(d.partitionOp))
	mux.HandleFunc("POST "+base+"/partition", d.withTable(d.partitionBy))
	mux.HandleFunc("POST "+base+"/unpartition", d.withTable(d.unpartition))
	mux.HandleFunc("GET /api/engines", d.withDB(d.engines))
	mux.HandleFunc("POST /api/databases/{db}/views", d.withDB(d.createView))
	mux.HandleFunc("GET "+base+"/view", d.withTable(d.view))
	mux.HandleFunc("POST "+base+"/view", d.withTable(d.replaceView))
}
