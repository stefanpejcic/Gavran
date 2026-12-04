// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/stefanpejcic/gavran/internal/query"
)

const (
	maxQueryText  = 4 << 20
	maxStatements = 500
)

// running maps session key and client query id to the server thread, for the cancel button.
type running struct {
	mu  sync.Mutex
	ids map[string]int64
}

func (r *running) set(k string, id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ids == nil {
		r.ids = map[string]int64{}
	}
	r.ids[k] = id
}

func (r *running) take(k string) (int64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.ids[k]
	delete(r.ids, k)
	return id, ok
}

type queryRequest struct {
	SQL       string `json:"sql"`
	Database  string `json:"database"`
	ID        string `json:"id"`
	Confirmed bool   `json:"confirmed"`
}

type queryResponse struct {
	Results []query.Result `json:"results"`
	// Stopped is set when a statement failed and the rest did not run
	Stopped bool `json:"stopped"`
}

func (d *dataAPI) runQuery(w http.ResponseWriter, r *http.Request, c conn) {
	var req queryRequest
	if !decodeJSONLimit(w, r, &req, maxQueryText) {
		return
	}
	var sts []query.Statement
	if c.srv.IsPostgres() {
		sts = query.SplitPG(req.SQL)
		if len(sts) > maxStatements {
			writeError(w, http.StatusBadRequest, "query.too_many_statements")
			return
		}
	}
	sp := query.NewSplitter(strings.NewReader(req.SQL))
	for !c.srv.IsPostgres() {
		st, err := sp.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
		sts = append(sts, st)
		if len(sts) > maxStatements {
			writeError(w, http.StatusBadRequest, "query.too_many_statements")
			return
		}
	}
	if len(sts) == 0 {
		writeError(w, http.StatusBadRequest, "query.empty")
		return
	}
	if !req.Confirmed {
		var risky []string
		for _, st := range sts {
			if query.Destructive(st.SQL) {
				risky = append(risky, st.SQL)
			}
		}
		if len(risky) > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "query.confirm", "statements": risky})
			return
		}
	}

	ctx, cancel := d.timeout(r.Context())
	defer cancel()
	// on PostgreSQL the chosen database has a pool of its own
	db, err := d.dbFor(ctx, c, req.Database)
	if err != nil {
		writeDBError(w, err)
		return
	}
	sess, err := query.Open(ctx, db, query.Options{Database: req.Database, MaxRows: d.maxRows(), Timeout: d.o.QueryTimeout, Server: c.srv})
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer sess.Close()
	if req.ID != "" {
		k := c.key + "|" + req.ID
		d.running.set(k, sess.ConnectionID())
		defer d.running.take(k)
	}

	resp := queryResponse{Results: []query.Result{}}
	for _, st := range sts {
		res := sess.Exec(ctx, st)
		resp.Results = append(resp.Results, res)
		if res.Error != nil {
			resp.Stopped = len(resp.Results) < len(sts)
			break
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (d *dataAPI) cancelQuery(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, ok := d.running.take(c.key + "|" + req.ID)
	if !ok {
		// it already finished
		w.WriteHeader(http.StatusNoContent)
		return
	}
	kill := query.Kill
	if c.srv.IsPostgres() {
		kill = query.KillPG
	}
	if err := kill(c.db, id); err != nil {
		writeQueryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
