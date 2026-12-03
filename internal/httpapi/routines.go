// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

type routineRequest struct {
	ddl.Routine
	Preview bool `json:"preview"`
}

func (d *dataAPI) routines(w http.ResponseWriter, r *http.Request, c conn) {
	list, err := schema.Routines(r.Context(), c.db, r.PathValue("db"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (d *dataAPI) routine(w http.ResponseWriter, r *http.Request, c conn) {
	typ, err := ddl.RoutineType(r.PathValue("type"))
	if err != nil {
		writeDDLError(w, err)
		return
	}
	rt, err := schema.RoutineDetail(r.Context(), c.db, r.PathValue("db"), typ, r.PathValue("name"))
	if errors.Is(err, schema.ErrNoRoutine) {
		writeError(w, http.StatusNotFound, "schema.routine_not_found")
		return
	}
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rt)
}

func (d *dataAPI) createRoutine(w http.ResponseWriter, r *http.Request, c conn) {
	var req routineRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	s, err := ddl.RoutineSQL(r.PathValue("db"), req.Routine)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDLIn(w, r, c, r.PathValue("db"), []string{s}, req.Preview, http.StatusCreated)
}

// replaceRoutine changes a routine. MySQL has no CREATE OR REPLACE for routines, so the new
// definition is first made under a throwaway name: if the server refuses it, the old one is untouched.
func (d *dataAPI) replaceRoutine(w http.ResponseWriter, r *http.Request, c conn) {
	var req routineRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	db, name := r.PathValue("db"), r.PathValue("name")
	typ, err := ddl.RoutineType(r.PathValue("type"))
	if err != nil {
		writeDDLError(w, err)
		return
	}
	req.Type = typ
	create, err := ddl.RoutineSQL(db, req.Routine)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	drop, err := ddl.DropRoutineSQL(db, typ, name)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	// a rename makes the new one first, so a name already taken stops it before anything is dropped
	stmts := []string{drop, create}
	if req.Name != name {
		stmts = []string{create, drop}
	}
	if req.Preview {
		d.runDDL(w, r, c, stmts, true, http.StatusOK)
		return
	}
	trial := req.Routine
	trial.Name = "gv_check_" + randomHex(8)
	check, _ := ddl.RoutineSQL(db, trial)
	dropCheck, _ := ddl.DropRoutineSQL(db, typ, trial.Name)
	d.replaceChecked(w, r, c, db, check, dropCheck, stmts)
}

// replaceChecked swaps an object that has no CREATE OR REPLACE: check makes the new definition under a
// throwaway name and dropCheck removes it, so a definition the server refuses stops before stmts drop the old one.
func (d *dataAPI) replaceChecked(w http.ResponseWriter, r *http.Request, c conn, db, check, dropCheck string, stmts []string) {
	cn, err := c.db.Conn(r.Context())
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer cn.Close()
	//nolint:gosec // the name is quoted by the one quoting helper
	if _, err := cn.ExecContext(r.Context(), "USE "+dialect.QuoteIdent(db)); err != nil {
		writeQueryError(w, err)
		return
	}
	for _, s := range append([]string{check, dropCheck}, stmts...) {
		//nolint:gosec // statements come from the ddl package, which validates and quotes every part
		if _, err := cn.ExecContext(r.Context(), s); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, ddlResponse{SQL: strings.Join(stmts, ";\n") + ";"})
}

func (d *dataAPI) dropRoutine(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Preview bool `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	s, err := ddl.DropRoutineSQL(r.PathValue("db"), r.PathValue("type"), r.PathValue("name"))
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusOK)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (d *dataAPI) routineRoutes(mux *http.ServeMux) {
	base := "/api/databases/{db}/routines"
	mux.HandleFunc("GET "+base, d.withDB(d.routines))
	mux.HandleFunc("POST "+base, d.withDB(d.createRoutine))
	mux.HandleFunc("GET "+base+"/{type}/{name}", d.withDB(d.routine))
	mux.HandleFunc("POST "+base+"/{type}/{name}", d.withDB(d.replaceRoutine))
	mux.HandleFunc("POST "+base+"/{type}/{name}/drop", d.withDB(d.dropRoutine))
}
