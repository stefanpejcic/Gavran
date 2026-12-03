// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"

	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/schema"
)

type triggerRequest struct {
	ddl.Trigger
	Preview bool `json:"preview"`
}

func (d *dataAPI) triggers(w http.ResponseWriter, r *http.Request, c conn) {
	list, err := schema.DatabaseTriggers(r.Context(), c.db, r.PathValue("db"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (d *dataAPI) createTrigger(w http.ResponseWriter, r *http.Request, c conn) {
	var req triggerRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	s, err := ddl.TriggerSQL(r.PathValue("db"), req.Trigger)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDLIn(w, r, c, r.PathValue("db"), []string{s}, req.Preview, http.StatusCreated)
}

// replaceTrigger changes a trigger; MySQL has no ALTER TRIGGER, so it is checked under another name first.
func (d *dataAPI) replaceTrigger(w http.ResponseWriter, r *http.Request, c conn) {
	var req triggerRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	db, name := r.PathValue("db"), r.PathValue("name")
	create, err := ddl.TriggerSQL(db, req.Trigger)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	drop, err := ddl.DropTriggerSQL(db, name)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	stmts := []string{drop, create}
	if req.Name != name {
		stmts = []string{create, drop}
	}
	if req.Preview {
		d.runDDL(w, r, c, stmts, true, http.StatusOK)
		return
	}
	trial := req.Trigger
	// the check copy must not be ordered against the trigger it replaces, which may be the one named
	trial.Name, trial.Order, trial.OrderTrigger = "gv_check_"+randomHex(8), "", ""
	check, _ := ddl.TriggerSQL(db, trial)
	dropCheck, _ := ddl.DropTriggerSQL(db, trial.Name)
	d.replaceChecked(w, r, c, db, check, dropCheck, stmts)
}

func (d *dataAPI) dropTrigger(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Preview bool `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	s, err := ddl.DropTriggerSQL(r.PathValue("db"), r.PathValue("name"))
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusOK)
}

type eventRequest struct {
	ddl.Event
	Preview bool `json:"preview"`
}

func (d *dataAPI) events(w http.ResponseWriter, r *http.Request, c conn) {
	list, scheduler, err := schema.Events(r.Context(), c.db, r.PathValue("db"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scheduler": scheduler, "events": list})
}

// saveEvent creates an event, or with a name in the path changes it in one ALTER EVENT.
func (d *dataAPI) saveEvent(w http.ResponseWriter, r *http.Request, c conn) {
	var req eventRequest
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	alter := r.PathValue("name")
	s, err := ddl.EventSQL(r.PathValue("db"), req.Event, alter)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	code := http.StatusCreated
	if alter != "" {
		code = http.StatusOK
	}
	d.runDDLIn(w, r, c, r.PathValue("db"), []string{s}, req.Preview, code)
}

func (d *dataAPI) dropEvent(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Preview bool `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	s, err := ddl.DropEventSQL(r.PathValue("db"), r.PathValue("name"))
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{s}, req.Preview, http.StatusOK)
}

func (d *dataAPI) triggerRoutes(mux *http.ServeMux) {
	t := "/api/databases/{db}/triggers"
	mux.HandleFunc("GET "+t, d.withDB(d.triggers))
	mux.HandleFunc("POST "+t, d.withDB(d.createTrigger))
	mux.HandleFunc("POST "+t+"/{name}", d.withDB(d.replaceTrigger))
	mux.HandleFunc("POST "+t+"/{name}/drop", d.withDB(d.dropTrigger))
	mux.HandleFunc("POST /api/databases/{db}/maintenance", d.withDB(d.maintain))
	mux.HandleFunc("POST /api/databases/{db}/search", d.withDB(d.searchDatabase))
	e := "/api/databases/{db}/events"
	mux.HandleFunc("GET "+e, d.withDB(d.events))
	mux.HandleFunc("POST "+e, d.withDB(d.saveEvent))
	mux.HandleFunc("POST "+e+"/{name}", d.withDB(d.saveEvent))
	mux.HandleFunc("POST "+e+"/{name}/drop", d.withDB(d.dropEvent))
}
