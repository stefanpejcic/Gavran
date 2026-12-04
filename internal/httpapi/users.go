// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/dbx"
	"github.com/stefanpejcic/gavran/internal/ddl"
	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/pg"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// Account statements carry passwords and names as string literals, which read differently under
// NO_BACKSLASH_ESCAPES, so they run on a connection with that mode off and put back after.
func (d *dataAPI) runAccount(ctx context.Context, c conn, stmts []string) error {
	cn, err := c.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer cn.Close()
	var mode string
	if err := cn.QueryRowContext(ctx, "SELECT @@SESSION.sql_mode").Scan(&mode); err != nil {
		return err
	}
	if _, err := cn.ExecContext(ctx, "SET SESSION sql_mode = REPLACE(@@SESSION.sql_mode, 'NO_BACKSLASH_ESCAPES', '')"); err != nil {
		return err
	}
	defer func() { _, _ = cn.ExecContext(context.WithoutCancel(ctx), "SET SESSION sql_mode = ?", mode) }()
	for _, s := range stmts {
		//nolint:gosec // statements come from the ddl package, which quotes every part
		if _, err := cn.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// accountAction answers a preview with the shown SQL, or runs the statements and answers with it.
func (d *dataAPI) accountAction(w http.ResponseWriter, r *http.Request, c conn, run []string, shown string, preview bool) {
	if !preview {
		if err := d.runAccount(r.Context(), c, run); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, ddlResponse{SQL: shown})
}

type accountRequest struct {
	ddl.Account
	Password  string      `json:"password"`
	Option    string      `json:"option"`
	To        ddl.Account `json:"to"`
	Grant     ddl.Grant   `json:"grant"`
	Line      int         `json:"line"`
	GrantRole ddl.Account `json:"grantRole"`
	Name      string      `json:"name"`
	Preview   bool        `json:"preview"`
}

func (d *dataAPI) accounts(w http.ResponseWriter, r *http.Request, c conn) {
	if c.srv.IsPostgres() {
		list, err := pg.Roles(r.Context(), c.db)
		if err != nil {
			writeQueryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	list, err := schema.Accounts(r.Context(), c.db, c.srv)
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// privilegeHolders answers the Privileges tab of a database or a table.
func (d *dataAPI) privilegeHolders(w http.ResponseWriter, r *http.Request, c conn) {
	if c.srv.IsPostgres() {
		db, err := d.dbFor(r.Context(), c, r.PathValue("db"))
		if err != nil {
			writeDBError(w, err)
			return
		}
		list, err := pg.PrivilegeHolders(r.Context(), db, r.PathValue("db"), tableSchema(r), r.PathValue("table"))
		if err != nil {
			writeQueryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	list, err := schema.PrivilegeHolders(r.Context(), c.db, c.srv, r.PathValue("db"), r.PathValue("table"))
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (d *dataAPI) accountGrants(w http.ResponseWriter, r *http.Request, c conn) {
	if c.srv.IsPostgres() {
		lines, err := d.pgRoleGrants(r.Context(), c, r.URL.Query().Get("user"))
		if errors.Is(err, pg.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found")
			return
		}
		if err != nil {
			writeQueryError(w, err)
			return
		}
		shown := make([]schema.GrantLine, len(lines))
		for i, l := range lines {
			shown[i] = l.GrantLine
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"grants": shown,
			"privileges": map[string][]string{"global": ddl.PGAttributes, "database": ddl.PGDatabasePrivileges,
				"schema": ddl.PGSchemaPrivileges, "table": ddl.PGTablePrivileges},
		})
		return
	}
	a := ddl.Account{User: r.URL.Query().Get("user"), Host: r.URL.Query().Get("host")}
	if _, err := ddl.DropUserSQL(a); err != nil {
		writeDDLError(w, err)
		return
	}
	lines, err := schema.Grants(r.Context(), c.db, a.SQL())
	if err != nil {
		writeQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"grants":     lines,
		"privileges": map[string][]string{"global": ddl.PrivilegesFor("", ""), "database": ddl.PrivilegesFor("d", ""), "table": ddl.PrivilegesFor("d", "t")},
	})
}

// accountChange handles every change to one account; op names it.
func (d *dataAPI) accountChange(w http.ResponseWriter, r *http.Request, c conn) {
	var req accountRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if c.srv.IsPostgres() {
		d.roleChange(w, r, c, req)
		return
	}
	maria := c.srv.Flavor == dialect.MariaDB
	var run []string
	var shown string
	var err error
	one := func(s string, e error) { run, shown, err = []string{s}, s, e }
	switch r.PathValue("op") {
	case "create":
		var s string
		s, shown, err = ddl.CreateUserSQL(req.Account, req.Password)
		run = []string{s}
	case "password":
		var s string
		s, shown, err = ddl.PasswordSQL(&req.Account, req.Password, maria)
		run = []string{s}
	case "option":
		one(ddl.AccountOptionSQL(req.Account, req.Option))
	case "rename":
		one(ddl.RenameUserSQL(req.Account, req.To))
	case "drop":
		one(ddl.DropUserSQL(req.Account))
	case "grant":
		one(ddl.GrantSQL(req.Account, req.Grant))
	case "revoke":
		lines, gerr := schema.Grants(r.Context(), c.db, req.SQL())
		if gerr != nil {
			writeQueryError(w, gerr)
			return
		}
		if req.Line < 0 || req.Line >= len(lines) {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
		one(ddl.RevokeSQL(req.Account, lines[req.Line]))
	case "role":
		one(ddl.RoleSQL(req.Name, maria))
	case "grant-role":
		run, err = ddl.GrantRoleSQL(req.GrantRole, req.Account, maria)
		shown = strings.Join(run, ";\n")
	default:
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		writeDDLError(w, err)
		return
	}
	d.accountAction(w, r, c, run, shown, req.Preview)
}

// ownPassword changes the logged-in account's password and the session along with it,
// so the user stays logged in with the new one.
func (d *dataAPI) ownPassword(w http.ResponseWriter, r *http.Request, c conn, s auth.Session) {
	var req struct {
		Password string `json:"password"`
		Preview  bool   `json:"preview"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if s.Temp {
		writeError(w, http.StatusConflict, "account.temporary")
		return
	}
	var run, shown string
	var err error
	if c.srv.IsPostgres() {
		run, shown, err = ddl.PGPasswordSQL("", req.Password)
	} else {
		run, shown, err = ddl.PasswordSQL(nil, req.Password, c.srv.Flavor == dialect.MariaDB)
	}
	if err != nil {
		writeDDLError(w, err)
		return
	}
	if req.Preview {
		writeJSON(w, http.StatusOK, ddlResponse{SQL: shown})
		return
	}
	if c.srv.IsPostgres() {
		//nolint:gosec // the statement comes from the ddl package, which quotes every part
		_, err = c.db.ExecContext(r.Context(), run)
	} else {
		err = d.runAccount(r.Context(), c, []string{run})
	}
	if err != nil {
		writeQueryError(w, err)
		return
	}
	d.o.Pool.Drop(dbx.Key(s.Server, s.User, s.Password))
	s.Password = req.Password
	if !d.issue(w, r, &s) {
		return
	}
	writeJSON(w, http.StatusOK, ddlResponse{SQL: shown})
}

func (d *dataAPI) userRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/users", d.withDB(d.accounts))
	mux.HandleFunc("GET /api/databases/{db}/privileges", d.withDB(d.privilegeHolders))
	mux.HandleFunc("GET /api/databases/{db}/tables/{table}/privileges", d.withDB(d.privilegeHolders))
	mux.HandleFunc("GET /api/users/grants", d.withDB(d.accountGrants))
	mux.HandleFunc("POST /api/users/{op}", d.withDB(d.accountChange))
	mux.HandleFunc("POST /api/account/password", d.withDBSession(d.ownPassword))
}

// pgRoleGrants reads a role's grants through the session, opening each database it may connect to.
func (d *dataAPI) pgRoleGrants(ctx context.Context, c conn, role string) ([]pg.GrantLine, error) {
	return pg.RoleGrants(ctx, c.db, role, func(database string) (*sql.DB, error) { return d.dbFor(ctx, c, database) })
}

// roleChange is accountChange for PostgreSQL roles; a grant or revoke on a schema or table runs in its database.
func (d *dataAPI) roleChange(w http.ResponseWriter, r *http.Request, c conn, req accountRequest) {
	var stmt, shown, database string
	var err error
	one := func(s string, e error) { stmt, shown, err = s, s, e }
	switch r.PathValue("op") {
	case "create":
		stmt, shown, err = ddl.PGCreateRoleSQL(req.User, req.Password, !req.Role)
	case "password":
		stmt, shown, err = ddl.PGPasswordSQL(req.User, req.Password)
	case "option":
		one(ddl.PGRoleOptionSQL(req.User, req.Option))
	case "rename":
		one(ddl.PGRenameRoleSQL(req.User, req.To.User))
	case "drop":
		one(ddl.PGDropRoleSQL(req.User))
	case "grant":
		stmt, database, err = ddl.PGGrantSQL(req.User, req.Grant)
		shown = stmt
	case "revoke":
		lines, gerr := d.pgRoleGrants(r.Context(), c, req.User)
		if gerr != nil {
			writeQueryError(w, gerr)
			return
		}
		if req.Line < 0 || req.Line >= len(lines) {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
		stmt, database = lines[req.Line].Revoke()
		shown = stmt
	case "role":
		stmt, shown, err = ddl.PGCreateRoleSQL(req.Name, "", false)
	case "grant-role":
		one(ddl.PGGrantRoleSQL(req.GrantRole.User, req.User))
	default:
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		writeDDLError(w, err)
		return
	}
	if !req.Preview {
		db, err := d.dbFor(r.Context(), c, database)
		if err != nil {
			writeDBError(w, err)
			return
		}
		//nolint:gosec // statements come from the ddl and pg packages, which quote every part
		if _, err := db.ExecContext(r.Context(), stmt); err != nil {
			writeQueryError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, ddlResponse{SQL: shown})
}
