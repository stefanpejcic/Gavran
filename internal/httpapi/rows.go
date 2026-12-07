// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/pg"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// exactCountLimit: above this estimate an unfiltered table shows the estimate instead of running COUNT(*).
const exactCountLimit = 100000

// maxRowBody allows editing large text values, which a 64 KB JSON limit would refuse.
const maxRowBody = 16 << 20

type structure struct {
	Columns     []schema.Column     `json:"columns"`
	Indexes     []schema.Index      `json:"indexes"`
	ForeignKeys []schema.ForeignKey `json:"foreignKeys"`
	Triggers    []schema.Trigger    `json:"triggers"`
	Key         []string            `json:"key"`
	View        bool                `json:"view"`
	// on PostgreSQL: the relation kind, its comment and the indexes that are constraints
	Kind        string `json:"kind,omitempty"`
	comment     string
	constraints map[string]bool
}

// loadStructure reads the whole table; with full false only what browsing rows needs, without keys and triggers.
func loadStructure(ctx context.Context, db *sql.DB, database, table string, full bool) (structure, error) {
	var s structure
	var err error
	if s.Columns, err = schema.Columns(ctx, db, database, table); err != nil {
		return s, err
	}
	if len(s.Columns) == 0 {
		return s, errNotFound
	}
	if s.Indexes, err = schema.Indexes(ctx, db, database, table); err != nil {
		return s, err
	}
	if full {
		if s.ForeignKeys, err = schema.ForeignKeys(ctx, db, database, table); err != nil {
			return s, err
		}
		if s.Triggers, err = schema.Triggers(ctx, db, database, table); err != nil {
			return s, err
		}
	}
	if s.View, err = schema.IsView(ctx, db, database, table); err != nil {
		return s, err
	}
	if !s.View {
		s.Key = schema.RowKey(s.Columns, s.Indexes)
	}
	return s, nil
}

var errNotFound = errors.New("not found")

// withTable loads the table's structure for row handlers, under the query timeout.
func (d *dataAPI) withTable(next func(http.ResponseWriter, *http.Request, conn, browse.Table, structure)) http.HandlerFunc {
	return d.tableHandler(true, next)
}

// withRowShape is withTable for reading rows, which runs on every page, sort and filter and needs only columns and key.
func (d *dataAPI) withRowShape(next func(http.ResponseWriter, *http.Request, conn, browse.Table, structure)) http.HandlerFunc {
	return d.tableHandler(false, next)
}

func (d *dataAPI) tableHandler(full bool, next func(http.ResponseWriter, *http.Request, conn, browse.Table, structure)) http.HandlerFunc {
	return d.withDB(func(w http.ResponseWriter, r *http.Request, c conn) {
		ctx, cancel := d.timeout(r.Context())
		defer cancel()
		r = r.WithContext(ctx)
		database, table := r.PathValue("db"), r.PathValue("table")
		if c.srv.IsPostgres() {
			db, err := d.dbFor(ctx, c, database)
			if err != nil {
				writeDBError(w, err)
				return
			}
			nsp := tableSchema(r)
			read := pg.ReadStructure
			if !full {
				read = pg.ReadRowShape
			}
			ps, err := read(ctx, db, nsp, table)
			if errors.Is(err, pg.ErrNotFound) {
				writeError(w, http.StatusNotFound, "schema.table_not_found")
				return
			}
			if err != nil {
				writeQueryError(w, err)
				return
			}
			s := structure{Columns: ps.Columns, Indexes: ps.Indexes, ForeignKeys: ps.ForeignKeys, Triggers: ps.Triggers, Key: ps.Key, View: ps.View,
				Kind: ps.Kind, comment: ps.Comment, constraints: ps.Constraints}
			c.db = db
			next(w, r, c, browse.Table{Database: database, Schema: nsp, Name: table, Columns: s.Columns, Key: s.Key, Postgres: true}, s)
			return
		}
		s, err := loadStructure(ctx, c.db, database, table, full)
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "schema.table_not_found")
			return
		}
		if err != nil {
			writeQueryError(w, err)
			return
		}
		next(w, r, c, browse.Table{Database: database, Name: table, Columns: s.Columns, Key: s.Key}, s)
	})
}

func (d *dataAPI) timeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if d.o.QueryTimeout > 0 {
		return context.WithTimeout(ctx, d.o.QueryTimeout)
	}
	return context.WithCancel(ctx)
}

func (d *dataAPI) maxRows() int {
	if d.o.MaxRows > 0 {
		return d.o.MaxRows
	}
	return 1000
}

type pageResponse struct {
	Rows  [][]any `json:"rows"`
	Keys  [][]any `json:"keys"`
	Total int64   `json:"total"`
	Exact bool    `json:"exact"`
	SQL   string  `json:"sql"`
	Ms    int64   `json:"ms"`
}

func (d *dataAPI) queryRows(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req browse.Request
	if !decodeJSON(w, r, &req) {
		return
	}
	page, err := browse.BuildPage(t, req, d.maxRows())
	if err != nil {
		writeError(w, http.StatusBadRequest, "browse.invalid")
		return
	}
	ctx := r.Context()
	start := time.Now()
	rows, err := c.db.QueryContext(ctx, page.Rows.Exec(), page.Rows.Args...)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	resp := pageResponse{Rows: [][]any{}, Keys: [][]any{}, SQL: page.Rows.Display()}
	for rows.Next() {
		cells, key, err := page.Scan(t, rows)
		if err != nil {
			_ = rows.Close()
			writeQueryError(w, err)
			return
		}
		resp.Rows = append(resp.Rows, cells)
		if key != nil {
			resp.Keys = append(resp.Keys, key)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		writeQueryError(w, err)
		return
	}
	resp.Ms = time.Since(start).Milliseconds()

	est, err := estimateRows(ctx, c.db, t)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	if len(req.Filters) == 0 && est > exactCountLimit {
		resp.Total, resp.Exact = est, false
	} else {
		if err := c.db.QueryRowContext(ctx, page.Count.Exec(), page.Count.Args...).Scan(&resp.Total); err != nil {
			writeQueryError(w, err)
			return
		}
		resp.Exact = true
	}
	writeJSON(w, http.StatusOK, resp)
}

func estimateRows(ctx context.Context, db *sql.DB, t browse.Table) (int64, error) {
	var n sql.NullInt64
	if t.Postgres {
		// the planner's estimate; -1 until the table was first analyzed, which counts as small
		err := db.QueryRowContext(ctx, `SELECT c.reltuples::bigint FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = $1 AND c.relname = $2`, t.Schema, t.Name).Scan(&n)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return n.Int64, err
	}
	err := db.QueryRowContext(ctx, "SELECT TABLE_ROWS FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?", t.Database, t.Name).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n.Int64, err
}

type changeResponse struct {
	SQL      string `json:"sql"`
	Affected int64  `json:"affected"`
	InsertID int64  `json:"insertId,omitempty"`
}

func (d *dataAPI) run(w http.ResponseWriter, r *http.Request, c conn, q browse.Query, code int) {
	res, err := c.db.ExecContext(r.Context(), q.Exec(), q.Args...)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	out := changeResponse{SQL: q.Display()}
	out.Affected, _ = res.RowsAffected()
	out.InsertID, _ = res.LastInsertId()
	writeJSON(w, code, out)
}

func writeBrowseError(w http.ResponseWriter, err error) {
	if errors.Is(err, browse.ErrReadOnly) {
		writeError(w, http.StatusConflict, "browse.read_only")
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "browse.invalid", "message": err.Error()})
}

func (d *dataAPI) insertRow(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, s structure) {
	var req struct {
		Values map[string]any `json:"values"`
	}
	if !decodeJSONLimit(w, r, &req, maxRowBody) {
		return
	}
	if s.View {
		writeError(w, http.StatusConflict, "browse.read_only")
		return
	}
	q, err := browse.BuildInsert(t, req.Values)
	if err != nil {
		writeBrowseError(w, err)
		return
	}
	d.run(w, r, c, q, http.StatusCreated)
}

func (d *dataAPI) updateRow(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req struct {
		Key    []any          `json:"key"`
		Values map[string]any `json:"values"`
	}
	if !decodeJSONLimit(w, r, &req, maxRowBody) {
		return
	}
	q, err := browse.BuildUpdate(t, req.Key, req.Values)
	if err != nil {
		writeBrowseError(w, err)
		return
	}
	d.run(w, r, c, q, http.StatusOK)
}

// deleteRows removes the selected rows in one transaction, so a failure leaves all of them.
func (d *dataAPI) deleteRows(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req struct {
		Keys [][]any `json:"keys"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Keys) == 0 || len(req.Keys) > d.maxRows() {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	qs := make([]browse.Query, len(req.Keys))
	for i, k := range req.Keys {
		q, err := browse.BuildDelete(t, k)
		if err != nil {
			writeBrowseError(w, err)
			return
		}
		qs[i] = q
	}
	ctx := r.Context()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	out := changeResponse{}
	for i, q := range qs {
		res, err := tx.ExecContext(ctx, q.Exec(), q.Args...)
		if err != nil {
			writeQueryError(w, err)
			return
		}
		n, _ := res.RowsAffected()
		out.Affected += n
		if i > 0 {
			out.SQL += ";\n"
		}
		out.SQL += q.Display()
	}
	if err := tx.Commit(); err != nil {
		writeQueryError(w, err)
		return
	}
	out.SQL += ";"
	if len(qs) == 1 {
		out.SQL = qs[0].Display()
	}
	writeJSON(w, http.StatusOK, out)
}

// downloadValue sends one full cell, for BLOBs and texts the grid only previews.
func (d *dataAPI) downloadValue(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var key []any
	if err := json.Unmarshal([]byte(r.URL.Query().Get("key")), &key); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	colName := r.URL.Query().Get("column")
	q, err := browse.BuildValue(t, key, colName)
	if err != nil {
		writeBrowseError(w, err)
		return
	}
	var column schema.Column
	for _, c := range t.Columns {
		if c.Name == colName {
			column = c
		}
	}
	var v sql.RawBytes
	//nolint:gosec // the statement comes from the browse package, which quotes every name and passes values as placeholders
	rows, err := c.db.QueryContext(r.Context(), q.Exec(), q.Args...)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	defer rows.Close()
	if !rows.Next() {
		writeError(w, http.StatusNotFound, "browse.row_not_found")
		return
	}
	if err := rows.Scan(&v); err != nil {
		writeQueryError(w, err)
		return
	}
	// PostgreSQL sends bytea as text, \x and hex digits; the download is the bytes themselves
	if t.Postgres && column.Kind == "binary" && len(v) >= 2 && v[0] == '\\' && v[1] == 'x' {
		if b, err := hex.DecodeString(string(v[2:])); err == nil {
			v = b
		}
	}
	ct, ext := "application/octet-stream", ".bin"
	if column.Kind != "binary" {
		ct, ext = "text/plain; charset=utf-8", ".txt"
		if column.Kind == "json" {
			ct, ext = "application/json", ".json"
		}
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.Itoa(len(v)))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": t.Name + "-" + column.Name + ext}))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(v)
}

func (d *dataAPI) rowRoutes(mux *http.ServeMux) {
	base := "/api/databases/{db}/tables/{table}"
	mux.HandleFunc("GET "+base+"/structure", d.withTable(d.structure))
	mux.HandleFunc("POST "+base+"/rows/query", d.withRowShape(d.queryRows))
	mux.HandleFunc("POST "+base+"/rows", d.withTable(d.insertRow))
	mux.HandleFunc("POST "+base+"/rows/update", d.withTable(d.updateRow))
	mux.HandleFunc("POST "+base+"/rows/delete", d.withTable(d.deleteRows))
	mux.HandleFunc("GET "+base+"/rows/value", d.withTable(d.downloadValue))
	mux.HandleFunc("GET "+base+"/fk-values", d.withTable(d.fkValues))
	mux.HandleFunc("POST "+base+"/replace", d.withTable(d.replaceText))
}
