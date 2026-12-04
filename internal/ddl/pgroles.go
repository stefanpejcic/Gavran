// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"slices"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// PostgreSQL has roles where MySQL has accounts: a role that may log in is a user, and a role has
// no host. Account.User names the role and Account.Host is ignored.

// Privileges per level on PostgreSQL; the global level holds role attributes, granted with ALTER ROLE.
var (
	PGAttributes         = []string{"SUPERUSER", "CREATEDB", "CREATEROLE", "LOGIN", "REPLICATION", "BYPASSRLS"}
	PGDatabasePrivileges = []string{"ALL PRIVILEGES", "CONNECT", "CREATE", "TEMPORARY"}
	PGSchemaPrivileges   = []string{"ALL PRIVILEGES", "USAGE", "CREATE"}
	PGTablePrivileges    = []string{"ALL PRIVILEGES", "SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"}
	pgColumnPrivileges   = []string{"SELECT", "INSERT", "UPDATE", "REFERENCES"}
)

func pgRoleName(name string) (string, error) {
	if name == "" || len(name) > 63 || strings.ContainsRune(name, 0) {
		return "", bad("invalid role name %q", name)
	}
	return pq(name), nil
}

// PGCreateRoleSQL renders CREATE ROLE, a user that logs in with a password or, without login, a group role.
func PGCreateRoleSQL(name, password string, login bool) (run, shown string, err error) {
	r, err := pgRoleName(name)
	if err != nil {
		return "", "", err
	}
	if !login {
		s := "CREATE ROLE " + r
		return s, s, nil
	}
	if password == "" {
		return "", "", bad("the account needs a password")
	}
	head := "CREATE ROLE " + r + " WITH LOGIN PASSWORD "
	return head + dialect.QuotePG(password), head + Masked, nil
}

// PGPasswordSQL renders ALTER ROLE ... PASSWORD; an empty name means the logged-in role.
func PGPasswordSQL(name, password string) (run, shown string, err error) {
	target := "CURRENT_USER"
	if name != "" {
		if target, err = pgRoleName(name); err != nil {
			return "", "", err
		}
	}
	if password == "" {
		return "", "", bad("the password is empty")
	}
	head := "ALTER ROLE " + target + " WITH PASSWORD "
	return head + dialect.QuotePG(password), head + Masked, nil
}

// PGRoleOptionSQL locks a role by taking its login away, unlocks it, or lets its password expire now.
func PGRoleOptionSQL(name, option string) (string, error) {
	r, err := pgRoleName(name)
	if err != nil {
		return "", err
	}
	clause, ok := map[string]string{"lock": "NOLOGIN", "unlock": "LOGIN", "expire": "VALID UNTIL 'now'"}[option]
	if !ok {
		return "", bad("unknown account option %q", option)
	}
	return "ALTER ROLE " + r + " WITH " + clause, nil
}

// PGRenameRoleSQL renders ALTER ROLE ... RENAME TO; PostgreSQL clears an MD5 password on rename.
func PGRenameRoleSQL(from, to string) (string, error) {
	f, err := pgRoleName(from)
	if err != nil {
		return "", err
	}
	t, err := pgRoleName(to)
	if err != nil {
		return "", err
	}
	return "ALTER ROLE " + f + " RENAME TO " + t, nil
}

// PGDropRoleSQL renders DROP ROLE.
func PGDropRoleSQL(name string) (string, error) {
	r, err := pgRoleName(name)
	if err != nil {
		return "", err
	}
	return "DROP ROLE " + r, nil
}

// PGGrantRoleSQL makes a role a member of another.
func PGGrantRoleSQL(role, to string) (string, error) {
	r, err := pgRoleName(role)
	if err != nil {
		return "", err
	}
	t, err := pgRoleName(to)
	if err != nil {
		return "", err
	}
	return "GRANT " + r + " TO " + t, nil
}

// PGPrivilegesFor lists what a level takes: role attributes with no database, then a database,
// a schema or a table.
func PGPrivilegesFor(g Grant) []string {
	switch {
	case g.Database == "":
		return PGAttributes
	case g.Table != "":
		return PGTablePrivileges
	case g.Schema != "":
		return PGSchemaPrivileges
	}
	return PGDatabasePrivileges
}

// PGGrantSQL renders a grant to a role and names the database it must run in; "" means any.
// With no database the privileges are role attributes, set with ALTER ROLE.
func PGGrantSQL(role string, g Grant) (stmt, database string, err error) {
	r, err := pgRoleName(role)
	if err != nil {
		return "", "", err
	}
	if len(g.Privileges) == 0 {
		return "", "", bad("no privileges")
	}
	allowed := PGPrivilegesFor(g)
	if len(g.Columns) > 0 {
		if g.Table == "" {
			return "", "", bad("columns need a table")
		}
		allowed = pgColumnPrivileges
	}
	cols := ""
	if len(g.Columns) > 0 {
		list := make([]string, len(g.Columns))
		for i, c := range g.Columns {
			if err := checkName("column", c); err != nil {
				return "", "", err
			}
			list[i] = pq(c)
		}
		cols = " (" + strings.Join(list, ", ") + ")"
	}
	privs := make([]string, len(g.Privileges))
	for i, p := range g.Privileges {
		up := strings.ToUpper(strings.TrimSpace(p))
		if !slices.Contains(allowed, up) {
			return "", "", bad("privilege %q does not apply here", p)
		}
		privs[i] = up + cols
	}
	if g.Database == "" {
		return "ALTER ROLE " + r + " WITH " + strings.Join(privs, " "), "", nil
	}
	if err := checkName("database", g.Database); err != nil {
		return "", "", err
	}
	var on string
	switch {
	case g.Table != "":
		nsp := g.Schema
		if nsp == "" {
			nsp = "public"
		}
		if err := checkName("table", g.Table); err != nil {
			return "", "", err
		}
		on = "TABLE " + pgTable(nsp, g.Table)
		database = g.Database
	case g.Schema != "":
		if err := checkName("schema", g.Schema); err != nil {
			return "", "", err
		}
		on = "SCHEMA " + pq(g.Schema)
		database = g.Database
	default:
		on = "DATABASE " + pq(g.Database)
	}
	s := "GRANT " + strings.Join(privs, ", ") + " ON " + on + " TO " + r
	if g.GrantOption {
		s += " WITH GRANT OPTION"
	}
	return s, database, nil
}
