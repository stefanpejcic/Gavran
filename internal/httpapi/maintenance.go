// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"

	"github.com/stefanpejcic/gavran/internal/ddl"
)

type maintenanceRow struct {
	Table   string `json:"table"`
	Op      string `json:"op"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

// maintain runs CHECK, ANALYZE, OPTIMIZE or REPAIR TABLE and returns the server's report, one row per message.
func (d *dataAPI) maintain(w http.ResponseWriter, r *http.Request, c conn) {
	var req struct {
		Op     string   `json:"op"`
		Tables []string `json:"tables"`
	}
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	q, err := ddl.MaintenanceSQL(r.PathValue("db"), req.Op, req.Tables)
	if err != nil {
		writeDDLError(w, err)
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
