// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// Roles lists the roles in the shape MySQL accounts are listed in: a role that cannot log in is a
// group role, Global holds the role's attributes and Grant whether it may manage other roles.
func Roles(ctx context.Context, db *sql.DB) ([]schema.AccountInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT rolname, rolcanlogin, COALESCE(rolvaliduntil < now(), false),
			concat_ws(', ', CASE WHEN rolsuper THEN 'SUPERUSER' END, CASE WHEN rolcreatedb THEN 'CREATEDB' END,
				CASE WHEN rolcreaterole THEN 'CREATEROLE' END, CASE WHEN rolreplication THEN 'REPLICATION' END,
				CASE WHEN rolbypassrls THEN 'BYPASSRLS' END),
			rolsuper OR rolcreaterole
		FROM pg_roles WHERE rolname NOT LIKE 'pg\_%' ORDER BY rolname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.AccountInfo{}
	for rows.Next() {
		var a schema.AccountInfo
		var login bool
		if err := rows.Scan(&a.User, &login, &a.Expired, &a.Global, &a.Grant); err != nil {
			return nil, err
		}
		a.Role = !login
		a.Password = login
		out = append(out, a)
	}
	return out, rows.Err()
}

// GrantLine is one thing a role holds, with the statement that takes it back and the database that runs in.
type GrantLine struct {
	schema.GrantLine
	revoke   string
	database string
}

// Revoke is the statement that takes the line back, and the database it runs in; "" means any.
func (g GrantLine) Revoke() (stmt, database string) { return g.revoke, g.database }

func q(name string) string { return dialect.QuoteIdentPG(name) }

// RoleGrants reads what a role holds: its attributes, the roles it is a member of, its privileges on
// databases and, in each database open() reaches, on schemas, tables and columns. The order is stable,
// so a line's index names it.
func RoleGrants(ctx context.Context, db *sql.DB, role string, open func(database string) (*sql.DB, error)) ([]GrantLine, error) {
	var out []GrantLine
	r := q(role)
	var attrs [6]bool
	err := db.QueryRowContext(ctx, `SELECT rolsuper, rolcreatedb, rolcreaterole, rolcanlogin, rolreplication, rolbypassrls FROM pg_roles WHERE rolname = $1`, role).
		Scan(&attrs[0], &attrs[1], &attrs[2], &attrs[3], &attrs[4], &attrs[5])
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	for i, name := range []string{"SUPERUSER", "CREATEDB", "CREATEROLE", "LOGIN", "REPLICATION", "BYPASSRLS"} {
		if attrs[i] {
			out = append(out, GrantLine{
				GrantLine: schema.GrantLine{Text: "ALTER ROLE " + r + " WITH " + name, Privileges: name, Revocable: true},
				revoke:    "ALTER ROLE " + r + " WITH NO" + name,
			})
		}
	}

	rows, err := db.QueryContext(ctx, `SELECT g.rolname, m.admin_option FROM pg_auth_members m
		JOIN pg_roles g ON g.oid = m.roleid JOIN pg_roles u ON u.oid = m.member WHERE u.rolname = $1 ORDER BY g.rolname`, role)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var group string
		var admin bool
		if err := rows.Scan(&group, &admin); err != nil {
			_ = rows.Close()
			return nil, err
		}
		text := "GRANT " + q(group) + " TO " + r
		if admin {
			text += " WITH ADMIN OPTION"
		}
		out = append(out, GrantLine{
			GrantLine: schema.GrantLine{Text: text, Privileges: group, Roles: true, GrantOption: admin, Revocable: true},
			revoke:    "REVOKE " + q(group) + " FROM " + r,
		})
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	lines, err := aclLines(ctx, db, role, "", `SELECT 'DATABASE', '', d.datname, '', a.privilege_type, a.is_grantable
		FROM pg_database d, aclexplode(d.datacl) a WHERE a.grantee = (SELECT oid FROM pg_roles WHERE rolname = $1)
		ORDER BY d.datname, a.privilege_type`)
	if err != nil {
		return nil, err
	}
	out = append(out, lines...)

	dbs, err := ConnectableDatabases(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, name := range dbs {
		ddb, err := open(name)
		if err != nil {
			// a database this login cannot open shows nothing rather than failing the rest
			continue
		}
		lines, err := aclLines(ctx, ddb, role, name, `SELECT 'SCHEMA', '', n.nspname, '', a.privilege_type, a.is_grantable
				FROM pg_namespace n, aclexplode(n.nspacl) a
				WHERE a.grantee = (SELECT oid FROM pg_roles WHERE rolname = $1) AND n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema'
			UNION ALL SELECT 'TABLE', n.nspname, c.relname, '', a.privilege_type, a.is_grantable
				FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace, aclexplode(c.relacl) a
				WHERE a.grantee = (SELECT oid FROM pg_roles WHERE rolname = $1) AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
			UNION ALL SELECT 'TABLE', n.nspname, c.relname, att.attname, a.privilege_type, a.is_grantable
				FROM pg_attribute att JOIN pg_class c ON c.oid = att.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace, aclexplode(att.attacl) a
				WHERE a.grantee = (SELECT oid FROM pg_roles WHERE rolname = $1) AND att.attnum > 0 AND NOT att.attisdropped
			ORDER BY 1, 2, 3, 4, 5`)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	return out, nil
}

// ConnectableDatabases lists the databases the logged-in role may connect to, templates left out.
func ConnectableDatabases(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT datname FROM pg_database WHERE datallowconn AND NOT datistemplate
		AND has_database_privilege(datname, 'CONNECT') ORDER BY datname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// aclLines groups the privilege rows of a query into one line per object; the query returns the
// object kind, its schema, its name, a column or "", the privilege and whether it may be passed on.
func aclLines(ctx context.Context, db *sql.DB, role, database, query string) ([]GrantLine, error) {
	rows, err := db.QueryContext(ctx, query, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type key struct{ kind, nsp, name, col string }
	var order []key
	privs := map[key][]string{}
	grantable := map[key]bool{}
	for rows.Next() {
		var k key
		var priv string
		var gr bool
		if err := rows.Scan(&k.kind, &k.nsp, &k.name, &k.col, &priv, &gr); err != nil {
			return nil, err
		}
		if _, seen := privs[k]; !seen {
			order = append(order, k)
		}
		privs[k] = append(privs[k], priv)
		grantable[k] = grantable[k] || gr
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]GrantLine, 0, len(order))
	for _, k := range order {
		on := k.kind + " " + q(k.name)
		if k.nsp != "" {
			on = k.kind + " " + q(k.nsp) + "." + q(k.name)
		}
		list := strings.Join(privs[k], ", ")
		if k.col != "" {
			parts := make([]string, len(privs[k]))
			for i, p := range privs[k] {
				parts[i] = p + " (" + q(k.col) + ")"
			}
			list = strings.Join(parts, ", ")
		}
		text := "GRANT " + list + " ON " + on + " TO " + q(role)
		if grantable[k] {
			text += " WITH GRANT OPTION"
		}
		where := database
		if k.kind == "DATABASE" {
			where = k.name
		}
		out = append(out, GrantLine{
			GrantLine: schema.GrantLine{Text: text, Privileges: list, On: where, GrantOption: grantable[k], Revocable: true},
			revoke:    "REVOKE " + list + " ON " + on + " FROM " + q(role),
			database:  database,
		})
	}
	return out, nil
}

// PrivilegeHolders lists who holds privileges on a database, or on a table when table is set: superusers,
// the owner, and each role or PUBLIC named in the access list. db is a pool of that database.
func PrivilegeHolders(ctx context.Context, db *sql.DB, database, nsp, table string) ([]schema.PrivilegeHolder, error) {
	query := `SELECT rolname, 'global', '', 'SUPERUSER', true FROM pg_roles WHERE rolsuper
		UNION ALL SELECT pg_get_userbyid(datdba), 'database', datname, 'OWNER', true FROM pg_database WHERE datname = $1
		UNION ALL SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END, 'database', d.datname,
			string_agg(a.privilege_type, ', ' ORDER BY a.privilege_type), bool_or(a.is_grantable)
			FROM pg_database d, aclexplode(d.datacl) a WHERE d.datname = $1 GROUP BY a.grantee, d.datname`
	args := []any{database}
	if table != "" {
		query = `SELECT rolname, 'global', '', 'SUPERUSER', true FROM pg_roles WHERE rolsuper
		UNION ALL SELECT pg_get_userbyid(c.relowner), 'table', $1 || '.' || c.relname, 'OWNER', true
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = $1 AND c.relname = $2
		UNION ALL SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END, 'table', $1 || '.' || c.relname,
			string_agg(a.privilege_type, ', ' ORDER BY a.privilege_type), bool_or(a.is_grantable)
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace, aclexplode(c.relacl) a
			WHERE n.nspname = $1 AND c.relname = $2 GROUP BY a.grantee, c.relname`
		args = []any{nsp, table}
	}
	rows, err := db.QueryContext(ctx, query+` ORDER BY 2, 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.PrivilegeHolder{}
	for rows.Next() {
		var h schema.PrivilegeHolder
		if err := rows.Scan(&h.User, &h.Level, &h.On, &h.Privileges, &h.Grant); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
