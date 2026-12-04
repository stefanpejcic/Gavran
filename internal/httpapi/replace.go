// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"

	"github.com/stefanpejcic/gavran/internal/browse"
)

// replaceText replaces text in one column of every row; the preview says how many rows change.
func (d *dataAPI) replaceText(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req struct {
		Column  string `json:"column"`
		Find    string `json:"find"`
		Replace string `json:"replace"`
		Preview bool   `json:"preview"`
	}
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	if s.View {
		writeError(w, http.StatusConflict, "browse.read_only")
		return
	}
	run, shown, count, err := browse.Replace(t, req.Column, req.Find, req.Replace)
	if err != nil {
		writeBrowseError(w, err)
		return
	}
	if req.Preview {
		var n int64
		//nolint:gosec // built by the browse package, which quotes every name; the text travels as arguments
		if err := c.db.QueryRowContext(r.Context(), count.Exec(), count.Args...).Scan(&n); err != nil {
			writeQueryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sql": shown, "rows": n})
		return
	}
	//nolint:gosec // built by the browse package, which quotes every name; the text travels as arguments
	res, err := c.db.ExecContext(r.Context(), run.Exec(), run.Args...)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	n, _ := res.RowsAffected()
	writeJSON(w, http.StatusOK, map[string]any{"sql": shown, "rows": n})
}
