// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/stefanpejcic/gavran/internal/browse"
	"github.com/stefanpejcic/gavran/internal/dump"
	"github.com/stefanpejcic/gavran/internal/pg"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// export streams a dump straight to the response. Once bytes are sent the status cannot change,
// so a failure midway aborts the connection and the browser marks the download as failed.
func (d *dataAPI) export(w http.ResponseWriter, r *http.Request, c conn) {
	q := r.URL.Query()
	database := r.PathValue("db")
	format := q.Get("format")
	var tables []string
	if v := q.Get("tables"); v != "" {
		if err := json.Unmarshal([]byte(v), &tables); err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
	}
	_, tableFormat := dump.TableFormats[format]
	if format != "sql" && !tableFormat || tableFormat && len(tables) != 1 {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	name := database
	if len(tables) == 1 {
		name += "-" + tables[0]
	}
	name += "-" + time.Now().UTC().Format("20060102-150405") + "." + format
	compress := q.Get("gzip") == "1"
	ctype := "application/sql; charset=utf-8"
	if tableFormat {
		ctype = dump.TableFormats[format]
	}
	// an xlsx file is a zip already
	compress = compress && format != "xlsx"
	if compress {
		name += ".gz"
		ctype = "application/gzip"
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")

	out := io.Writer(w)
	var gz *gzip.Writer
	if compress {
		gz = gzip.NewWriter(w)
		out = gz
	}
	var err error
	switch {
	case c.srv.IsPostgres() && tableFormat:
		// a PostgreSQL table sits in a schema, public unless the request names another
		nsp := q.Get("schema")
		if nsp == "" {
			nsp = "public"
		}
		var db *sql.DB
		var ps pg.Structure
		if db, err = d.dbFor(r.Context(), c, database); err == nil {
			ps, err = pg.ReadStructure(r.Context(), db, nsp, tables[0])
		}
		if err == nil {
			err = dump.ExportTablePG(r.Context(), db, nsp, tables[0], ps.Columns, "", nil, format, out)
		}
	case tableFormat:
		err = dump.ExportTable(r.Context(), c.db, database, tables[0], "", nil, format, out)
	case c.srv.IsPostgres():
		// with a schema given, the tables are in it; otherwise each name is schema.table or a table in public
		if nsp := q.Get("schema"); nsp != "" {
			for i, t := range tables {
				tables[i] = nsp + "." + t
			}
		}
		var db *sql.DB
		if db, err = d.dbFor(r.Context(), c, database); err == nil {
			err = dump.ExportSQLPG(r.Context(), db, c.srv, dump.Options{
				Database: database, Tables: tables, Version: d.o.Version,
				Structure: q.Get("structure") != "0", Data: q.Get("data") != "0", Drop: q.Get("drop") != "0",
				Routines: q.Get("routines") != "0",
			}, out)
		}
	default:
		err = dump.ExportSQL(r.Context(), c.db, c.srv, dump.Options{
			Database: database, Tables: tables, Version: d.o.Version,
			Structure: q.Get("structure") != "0", Data: q.Get("data") != "0", Drop: q.Get("drop") != "0",
			Routines: q.Get("routines") != "0",
		}, out)
	}
	if err == nil && gz != nil {
		err = gz.Close()
	}
	if err != nil {
		slog.Warn("export failed", "err", err)
		panic(http.ErrAbortHandler)
	}
}

type importEvent struct {
	Progress *dump.Progress `json:"progress,omitempty"`
	Done     *dump.Progress `json:"done,omitempty"`
	Failure  *dump.Failure  `json:"error,omitempty"`
}

// importData reads the upload as it arrives and answers with one JSON line per progress step.
func (d *dataAPI) importData(w http.ResponseWriter, r *http.Request, c conn) {
	q := r.URL.Query()
	database := r.PathValue("db")
	format := q.Get("format")
	if format != "sql" && !dump.ImportFormats[format] {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	if format == "sql" && c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), c, database)
		if err != nil {
			writeDBError(w, err)
			return
		}
		c.db = db
	}
	limit := d.o.ImportMaxSize
	if limit <= 0 {
		limit = 512 << 20
	}
	if r.ContentLength > limit {
		writeError(w, http.StatusRequestEntityTooLarge, "import.too_large")
		return
	}
	body := http.MaxBytesReader(w, r.Body, limit)

	var t browse.Table
	if format != "sql" {
		var ok bool
		if t, ok = d.importTarget(w, r, &c, database, q.Get("table")); !ok {
			return
		}
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	// reading the body and writing the response at once needs full duplex on HTTP/1
	rc := http.NewResponseController(w)
	_ = rc.EnableFullDuplex()
	var mu sync.Mutex
	enc := json.NewEncoder(w)
	send := func(e importEvent) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(e)
		_ = rc.Flush()
	}
	report := func(p dump.Progress) { send(importEvent{Progress: &p}) }

	var p dump.Progress
	var err error
	if format != "sql" {
		p, err = dump.ImportTable(r.Context(), c.db, t, format, body, report)
	} else if c.srv.IsPostgres() {
		p, err = dump.ImportSQLPG(r.Context(), c.db, body, d.o.QueryTimeout, report)
	} else {
		p, err = dump.ImportSQL(r.Context(), c.db, database, body, d.o.QueryTimeout, report)
	}
	if err != nil {
		var f *dump.Failure
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &f):
		case errors.As(err, &tooBig):
			f = &dump.Failure{Statement: p.Statements + 1, Message: "the file is larger than the import limit"}
		default:
			f = &dump.Failure{Statement: p.Statements + 1, Message: strings.TrimSpace(err.Error())}
		}
		send(importEvent{Failure: f, Progress: &p})
		return
	}
	send(importEvent{Done: &p})
}

// importTarget reads the table a CSV, JSON or XLSX file goes into; on PostgreSQL it also points
// c.db at the database's own pool.
func (d *dataAPI) importTarget(w http.ResponseWriter, r *http.Request, c *conn, database, table string) (browse.Table, bool) {
	if c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), *c, database)
		if err != nil {
			writeDBError(w, err)
			return browse.Table{}, false
		}
		nsp := r.URL.Query().Get("schema")
		if nsp == "" {
			nsp = "public"
		}
		s, err := pg.ReadStructure(r.Context(), db, nsp, table)
		if errors.Is(err, pg.ErrNotFound) {
			writeError(w, http.StatusNotFound, "schema.table_not_found")
			return browse.Table{}, false
		}
		if err != nil {
			writeQueryError(w, err)
			return browse.Table{}, false
		}
		c.db = db
		return browse.Table{Database: database, Schema: nsp, Name: table, Columns: s.Columns, Key: s.Key, Postgres: true}, true
	}
	cols, err := schema.Columns(r.Context(), c.db, database, table)
	if err != nil {
		writeQueryError(w, err)
		return browse.Table{}, false
	}
	if len(cols) == 0 {
		writeError(w, http.StatusNotFound, "schema.table_not_found")
		return browse.Table{}, false
	}
	idx, err := schema.Indexes(r.Context(), c.db, database, table)
	if err != nil {
		writeQueryError(w, err)
		return browse.Table{}, false
	}
	return browse.Table{Database: database, Name: table, Columns: cols, Key: schema.RowKey(cols, idx)}, true
}

func (d *dataAPI) dumpRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/databases/{db}/export", d.withDB(d.export))
	mux.HandleFunc("POST /api/databases/{db}/import", d.withDB(d.importData))
	mux.HandleFunc("POST /api/databases/{db}/copy", d.withDB(d.copyDatabase))
	mux.HandleFunc("POST /api/databases/{db}/tables/{table}/rows/export", d.withTable(d.exportRows))
}

// exportRows sends the rows selected in the grid as CSV or INSERT statements.
func (d *dataAPI) exportRows(w http.ResponseWriter, r *http.Request, c conn, t browse.Table, _ structure) {
	var req struct {
		Keys   [][]any `json:"keys"`
		Format string  `json:"format"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<20) {
		return
	}
	_, tableFormat := dump.TableFormats[req.Format]
	if len(req.Keys) > d.maxRows() || !tableFormat && req.Format != "sql" {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	where, args, err := browse.KeysWhere(t, req.Keys)
	if err != nil {
		writeBrowseError(w, err)
		return
	}
	name := t.Database + "-" + t.Name + "-selection." + req.Format
	ctype := "application/sql; charset=utf-8"
	if tableFormat {
		ctype = dump.TableFormats[req.Format]
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	switch {
	case t.Postgres && !tableFormat:
		err = dump.ExportInsertsPG(r.Context(), c.db, t.Schema, t.Name, where, args, w)
	case t.Postgres:
		err = dump.ExportTablePG(r.Context(), c.db, t.Schema, t.Name, t.Columns, where, args, req.Format, w)
	case tableFormat:
		err = dump.ExportTable(r.Context(), c.db, t.Database, t.Name, where, args, req.Format, w)
	default:
		err = dump.ExportInserts(r.Context(), c.db, t.Database, t.Name, where, args, w)
	}
	if err != nil {
		slog.Warn("export failed", "err", err)
		panic(http.ErrAbortHandler)
	}
}
