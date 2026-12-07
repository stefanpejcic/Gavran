// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"sync"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/pg"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// conn is what a data handler gets: the user's pool and what server it talks to.
type conn struct {
	db  *sql.DB
	srv dialect.Server
	key string
	// what dbFor needs to open a PostgreSQL database of the same session
	target         dbx.Target
	user, password string
}

// dbFor returns the pool for one database: the session's own on MySQL, where a connection sees every database,
// and a pool of its own per database on PostgreSQL, where a connection belongs to one.
func (d *dataAPI) dbFor(ctx context.Context, c conn, database string) (*sql.DB, error) {
	if !c.srv.IsPostgres() || database == "" {
		return c.db, nil
	}
	t := c.target
	t.Database = database
	return d.o.Pool.Get(ctx, dbx.DatabaseKey(c.key, database), func(ctx context.Context) (*sql.DB, error) {
		return d.o.Opener.Open(ctx, t, c.user, c.password)
	})
}

type dataAPI struct {
	*authAPI
	// servers caches the detected version per pool key; it is cheap to lose
	servers sync.Map
	running running
}

// target maps a stored session back to where it connects.
func (a *authAPI) target(s auth.Session) (dbx.Target, bool) {
	if a.o.Mode == config.ModeSocket {
		path, engine, ok := config.SocketTarget(a.o.Sockets, a.o.Engine, s.Server)
		return dbx.Target{Socket: path, Engine: engine, Database: s.Database}, ok
	}
	if a.o.Mode == config.ModeAny {
		host, port, err := net.SplitHostPort(s.Server)
		if err != nil {
			return dbx.Target{}, false
		}
		p, err := strconv.Atoi(port)
		return dbx.Target{Host: host, Port: p, Engine: a.o.Engine}, err == nil
	}
	for _, srv := range a.o.Servers {
		if srv.Name == s.Server {
			return dbx.Target{Host: srv.Host, Port: srv.Port, Engine: srv.Engine, Source: srv.Source, Database: s.Database}, true
		}
	}
	return dbx.Target{}, false
}

// withDB adds the user's database connection to withSession; a restart or idle close just reconnects here.
func (d *dataAPI) withDB(next func(http.ResponseWriter, *http.Request, conn)) http.HandlerFunc {
	return d.withDBSession(func(w http.ResponseWriter, r *http.Request, c conn, _ auth.Session) { next(w, r, c) })
}

// withDBSession is withDB that also hands over the session, for handlers that change it.
func (d *dataAPI) withDBSession(next func(http.ResponseWriter, *http.Request, conn, auth.Session)) http.HandlerFunc {
	return d.withSession(func(w http.ResponseWriter, r *http.Request, s auth.Session) {
		t, ok := d.target(s)
		if !ok {
			// the admin removed the server this session pointed at
			writeError(w, http.StatusUnauthorized, "auth.required")
			return
		}
		key := dbx.Key(s.Server, s.User, s.Password)
		db, err := d.o.Pool.Get(r.Context(), key, func(ctx context.Context) (*sql.DB, error) {
			return d.o.Opener.Open(ctx, t, s.User, s.Password)
		})
		if err != nil {
			if errors.Is(err, dbx.ErrInvalidCredentials) {
				writeError(w, http.StatusUnauthorized, "auth.required")
				return
			}
			writeDBError(w, err)
			return
		}
		var srv dialect.Server
		if v, ok := d.servers.Load(key); ok {
			srv = v.(dialect.Server)
		} else {
			detect := schema.DetectServer
			if t.Engine == config.EnginePostgres {
				detect = pg.DetectServer
			}
			if srv, err = detect(r.Context(), db); err != nil {
				writeQueryError(w, err)
				return
			}
			d.servers.Store(key, srv)
		}
		next(w, r, conn{db: db, srv: srv, key: key, target: t, user: s.User, password: s.Password}, s)
	})
}

// writeQueryError reports a failed user action: the server's own error is the user's to read, anything else is ours.
func writeQueryError(w http.ResponseWriter, err error) {
	var me *mysql.MySQLError
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &me):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "db.error", "number": me.Number, "message": me.Message})
	case errors.As(err, &pe):
		// PostgreSQL names its errors with a five character SQLSTATE instead of a number
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "db.error", "sqlstate": pe.Code, "message": pe.Message})
	case errors.Is(err, context.Canceled):
		writeError(w, 499, "request.canceled")
	default:
		slog.Warn("query failed", "err", err)
		writeError(w, http.StatusBadGateway, "db.unreachable")
	}
}

func (d *dataAPI) server(w http.ResponseWriter, r *http.Request, c conn) {
	var user string
	q := "SELECT CURRENT_USER()"
	if c.srv.IsPostgres() {
		q = "SELECT current_user"
	}
	if err := c.db.QueryRowContext(r.Context(), q).Scan(&user); err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"server": c.srv, "name": c.srv.Name(), "account": user})
}

type appInfo struct {
	Version       string `json:"version"`
	Go            string `json:"go"`
	Mode          string `json:"mode"`
	QueryTimeout  int    `json:"queryTimeout"`
	MaxRows       int    `json:"maxRows"`
	ImportMaxSize int64  `json:"importMaxSize"`
}

// serverInfo answers the start page: the server, this connection, and the limits Gavran applies.
func (d *dataAPI) serverInfo(w http.ResponseWriter, r *http.Request, c conn) {
	info, err := schema.Info(r.Context(), c.db)
	if c.srv.IsPostgres() {
		info, err = pg.Info(r.Context(), c.db)
	}
	if err != nil {
		writeQueryError(w, err)
		return
	}
	app := appInfo{
		Version: d.o.Version, Go: runtime.Version(), Mode: string(d.o.Mode),
		QueryTimeout: int(d.o.QueryTimeout.Seconds()), MaxRows: d.o.MaxRows, ImportMaxSize: d.o.ImportMaxSize,
	}
	writeJSON(w, http.StatusOK, map[string]any{"server": info, "flavor": c.srv, "name": c.srv.Name(), "app": app})
}

func (d *dataAPI) databases(w http.ResponseWriter, r *http.Request, c conn) {
	list, err := schema.Databases(r.Context(), c.db, c.srv)
	if c.srv.IsPostgres() {
		list, err = pg.Databases(r.Context(), c.db)
	}
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type createDatabaseRequest struct {
	Name      string `json:"name"`
	Collation string `json:"collation"`
}

func (d *dataAPI) createDatabase(w http.ResponseWriter, r *http.Request, c conn) {
	var req createDatabaseRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if c.srv.IsPostgres() {
		stmts, err := ddl.PGCreateDatabase(req.Name)
		if err != nil {
			writeError(w, http.StatusBadRequest, "schema.invalid_name")
			return
		}
		d.exec(w, r, c, stmts[0], http.StatusCreated)
		return
	}
	q, err := schema.CreateDatabaseSQL(req.Name, req.Collation)
	if err != nil {
		writeError(w, http.StatusBadRequest, "schema.invalid_name")
		return
	}
	d.exec(w, r, c, q, http.StatusCreated)
}

func (d *dataAPI) dropDatabase(w http.ResponseWriter, r *http.Request, c conn) {
	if c.srv.IsPostgres() {
		name := r.PathValue("db")
		stmts, err := ddl.PGDropDatabase(name, c.srv.AtLeast(13, 0))
		if err != nil {
			writeError(w, http.StatusBadRequest, "schema.invalid_name")
			return
		}
		// the session's own connections to the database would keep it from being dropped
		d.o.Pool.Drop(dbx.DatabaseKey(c.key, name))
		d.exec(w, r, c, stmts[0], http.StatusOK)
		return
	}
	q, err := schema.DropDatabaseSQL(r.PathValue("db"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "schema.invalid_name")
		return
	}
	d.exec(w, r, c, q, http.StatusOK)
}

// exec runs one generated statement and answers with the SQL, so the UI can show what ran.
func (d *dataAPI) exec(w http.ResponseWriter, r *http.Request, c conn, q string, code int) {
	//nolint:gosec // q is generated DDL with quoted identifiers
	if _, err := c.db.ExecContext(r.Context(), q); err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, code, map[string]string{"sql": q})
}

func (d *dataAPI) tables(w http.ResponseWriter, r *http.Request, c conn) {
	if c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), c, r.PathValue("db"))
		if err != nil {
			writeDBError(w, err)
			return
		}
		list, err := pg.Tables(r.Context(), db)
		if err != nil {
			writeQueryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	list, err := schema.Tables(r.Context(), c.db, c.srv, r.PathValue("db"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// schemas lists a PostgreSQL database's schemas, for placing a table in one.
func (d *dataAPI) schemas(w http.ResponseWriter, r *http.Request, c conn) {
	if !c.srv.IsPostgres() {
		writeJSON(w, http.StatusOK, []string{})
		return
	}
	db, err := d.dbFor(r.Context(), c, r.PathValue("db"))
	if err != nil {
		writeDBError(w, err)
		return
	}
	list, err := pg.Schemas(r.Context(), db)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// completions feeds the SQL editor's autocomplete with one database's tables and columns.
func (d *dataAPI) completions(w http.ResponseWriter, r *http.Request, c conn) {
	if c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), c, r.PathValue("db"))
		if err != nil {
			writeDBError(w, err)
			return
		}
		m, err := pg.ColumnNames(r.Context(), db)
		if err != nil {
			writeQueryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, m)
		return
	}
	m, err := schema.ColumnNames(r.Context(), c.db, r.PathValue("db"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// diagram feeds the designer with every table, column and foreign key of a database.
func (d *dataAPI) diagram(w http.ResponseWriter, r *http.Request, c conn) {
	out, err := schema.ReadDiagram(r.Context(), c.db, r.PathValue("db"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d *dataAPI) collations(w http.ResponseWriter, r *http.Request, c conn) {
	list, err := schema.Collations(r.Context(), c.db)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	def, err := schema.ServerCollation(r.Context(), c.db)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"default": def, "collations": list})
}

func (d *dataAPI) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/server", d.withDB(d.server))
	mux.HandleFunc("GET /api/server/info", d.withDB(d.serverInfo))
	mux.HandleFunc("GET /api/databases", d.withDB(d.databases))
	mux.HandleFunc("POST /api/databases", d.withDB(d.createDatabase))
	mux.HandleFunc("DELETE /api/databases/{db}", d.withDB(d.dropDatabase))
	mux.HandleFunc("GET /api/databases/{db}/tables", d.withDB(d.tables))
	mux.HandleFunc("GET /api/databases/{db}/schemas", d.withDB(d.schemas))
	mux.HandleFunc("GET /api/collations", d.withDB(d.collations))
	mux.HandleFunc("GET /api/databases/{db}/columns", d.withDB(d.completions))
	mux.HandleFunc("GET /api/databases/{db}/diagram", d.withDB(d.diagram))
	d.rowRoutes(mux)
	d.ddlRoutes(mux)
	d.routineRoutes(mux)
	d.triggerRoutes(mux)
	d.serverPageRoutes(mux)
	d.userRoutes(mux)
	d.dumpRoutes(mux)
	mux.HandleFunc("POST /api/query", d.withDB(d.runQuery))
	mux.HandleFunc("POST /api/query/cancel", d.withDB(d.cancelQuery))
}
