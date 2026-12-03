// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"
	"strings"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/schema"
)

func (d *dataAPI) partitions(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	p, err := schema.Partitions(r.Context(), c.db, t.Database, t.Name)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// these answer with a row of results per partition, like CHECK TABLE; the rest change data and are confirmed first
var reportingPartitionOps = map[string]bool{"analyze": true, "check": true, "optimize": true, "repair": true}

func (d *dataAPI) partitionOp(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req struct {
		Names   []string `json:"names"`
		Preview bool     `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	op := strings.ToLower(r.PathValue("op"))
	q, err := ddl.PartitionOp(t.Database, t.Name, op, req.Names)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	if !reportingPartitionOps[op] {
		d.runDDL(w, r, c, []string{q}, req.Preview, http.StatusOK)
		return
	}
	//nolint:gosec // the statement comes from the ddl package, which validates and quotes every part
	rows, err := c.db.QueryContext(r.Context(), q)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer rows.Close()
	out := []maintenanceRow{}
	for rows.Next() {
		var m maintenanceRow
		if err := rows.Scan(&m.Table, &m.Op, &m.Type, &m.Message); err != nil {
			writeQueryError(w, err)
			return
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sql": q, "results": out})
}

func (d *dataAPI) partitionBy(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req struct {
		Method  string   `json:"method"`
		Columns []string `json:"columns"`
		Count   int      `json:"count"`
		Preview bool     `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.View {
		writeError(w, http.StatusConflict, "ddl.view")
		return
	}
	q, err := ddl.PartitionBy(t.Database, t.Name, req.Method, req.Columns, req.Count)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{q}, req.Preview, http.StatusOK)
}

func (d *dataAPI) unpartition(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req struct {
		Preview bool `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	q, err := ddl.RemovePartitioning(t.Database, t.Name)
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.runDDL(w, r, c, []string{q}, req.Preview, http.StatusOK)
}
