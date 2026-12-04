// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"slices"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Account names a MySQL account, user@host. A MariaDB role has no host and is named alone.
type Account struct {
	User string `json:"user"`
	Host string `json:"host"`
	Role bool   `json:"role"`
}

// SQL writes the account as 'user'@'host', or a hostless role as 'name'.
func (a Account) SQL() string {
	if a.Role && a.Host == "" {
		return dialect.QuoteString(a.User)
	}
	return dialect.QuoteString(a.User) + "@" + dialect.QuoteString(a.Host)
}

func (a Account) check() error {
	if a.User == "" && a.Host == "" || len([]rune(a.User)) > 80 || len(a.Host) > 255 || strings.ContainsRune(a.User+a.Host, 0) {
		return bad("invalid account %q@%q", a.User, a.Host)
	}
	return nil
}

// Masked stands in for a password in the SQL shown to the user.
const Masked = "'********'"

// CreateUserSQL renders CREATE USER; the second statement is the one shown, with the password hidden.
func CreateUserSQL(a Account, password string) (run, shown string, err error) {
	if err := a.check(); err != nil {
		return "", "", err
	}
	if password == "" {
		return "", "", bad("the account needs a password")
	}
	head := "CREATE USER " + a.SQL() + " IDENTIFIED BY "
	return head + dialect.QuoteString(password), head + Masked, nil
}

// PasswordSQL renders ALTER USER ... IDENTIFIED BY; a nil account means the logged-in one.
// MariaDB asks for CREATE USER even for ALTER USER CURRENT_USER(), so there SET PASSWORD changes one's own.
func PasswordSQL(a *Account, password string, mariadb bool) (run, shown string, err error) {
	if a == nil && mariadb && password != "" {
		return "SET PASSWORD = PASSWORD(" + dialect.QuoteString(password) + ")", "SET PASSWORD = PASSWORD(" + Masked + ")", nil
	}
	target := "CURRENT_USER()"
	if a != nil {
		if err := a.check(); err != nil {
			return "", "", err
		}
		target = a.SQL()
	}
	if password == "" {
		return "", "", bad("the password is empty")
	}
	head := "ALTER USER " + target + " IDENTIFIED BY "
	return head + dialect.QuoteString(password), head + Masked, nil
}

// AccountOptionSQL renders ALTER USER for lock, unlock or expire.
func AccountOptionSQL(a Account, option string) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	clause, ok := map[string]string{"lock": "ACCOUNT LOCK", "unlock": "ACCOUNT UNLOCK", "expire": "PASSWORD EXPIRE"}[option]
	if !ok {
		return "", bad("unknown account option %q", option)
	}
	return "ALTER USER " + a.SQL() + " " + clause, nil
}

// RenameUserSQL renders RENAME USER.
func RenameUserSQL(from, to Account) (string, error) {
	if err := from.check(); err != nil {
		return "", err
	}
	if err := to.check(); err != nil {
		return "", err
	}
	return "RENAME USER " + from.SQL() + " TO " + to.SQL(), nil
}

// DropUserSQL renders DROP USER, or DROP ROLE for a hostless MariaDB role.
func DropUserSQL(a Account) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	if a.Role && a.Host == "" {
		return "DROP ROLE " + a.SQL(), nil
	}
	return "DROP USER " + a.SQL(), nil
}

// Privilege lists per level, as the servers name them; ALL grants everything the level takes.
var (
	globalPrivileges = []string{"ALL PRIVILEGES", "SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "RELOAD", "SHUTDOWN", "PROCESS", "FILE",
		"REFERENCES", "INDEX", "ALTER", "SHOW DATABASES", "SUPER", "CREATE TEMPORARY TABLES", "LOCK TABLES", "EXECUTE", "REPLICATION SLAVE",
		"REPLICATION CLIENT", "CREATE VIEW", "SHOW VIEW", "CREATE ROUTINE", "ALTER ROUTINE", "CREATE USER", "EVENT", "TRIGGER", "CREATE TABLESPACE"}
	databasePrivileges = []string{"ALL PRIVILEGES", "SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "REFERENCES", "INDEX", "ALTER",
		"CREATE TEMPORARY TABLES", "LOCK TABLES", "EXECUTE", "CREATE VIEW", "SHOW VIEW", "CREATE ROUTINE", "ALTER ROUTINE", "EVENT", "TRIGGER"}
	tablePrivileges  = []string{"ALL PRIVILEGES", "SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "REFERENCES", "INDEX", "ALTER", "CREATE VIEW", "SHOW VIEW", "TRIGGER"}
	columnPrivileges = []string{"SELECT", "INSERT", "UPDATE", "REFERENCES"}
)

// PrivilegesFor lists what a level takes: global with no database, database with no table, else table.
func PrivilegesFor(database, table string) []string {
	switch {
	case database == "":
		return globalPrivileges
	case table == "":
		return databasePrivileges
	}
	return tablePrivileges
}

// Grant asks for privileges on a level. Columns, given with a table, limit the column privileges to them.
type Grant struct {
	Privileges  []string `json:"privileges"`
	Database    string   `json:"database"`
	Table       string   `json:"table"`
	Columns     []string `json:"columns"`
	GrantOption bool     `json:"grantOption"`
	// Schema places a PostgreSQL grant on a schema, or on a table in it
	Schema string `json:"schema"`
}

// GrantSQL renders GRANT. A database name is escaped, since _ and % in GRANT ON db.* are wildcards.
func GrantSQL(a Account, g Grant) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	if g.Table != "" && g.Database == "" {
		return "", bad("a table needs its database")
	}
	allowed := PrivilegesFor(g.Database, g.Table)
	if len(g.Columns) > 0 {
		if g.Table == "" {
			return "", bad("columns need a table")
		}
		allowed = columnPrivileges
	}
	if len(g.Privileges) == 0 {
		return "", bad("no privileges")
	}
	cols := ""
	if len(g.Columns) > 0 {
		list := make([]string, len(g.Columns))
		for i, c := range g.Columns {
			if err := checkName("column", c); err != nil {
				return "", err
			}
			list[i] = q(c)
		}
		cols = " (" + strings.Join(list, ", ") + ")"
	}
	privs := make([]string, len(g.Privileges))
	for i, p := range g.Privileges {
		up := strings.ToUpper(strings.TrimSpace(p))
		if !slices.Contains(allowed, up) {
			return "", bad("privilege %q does not apply here", p)
		}
		privs[i] = up + cols
	}
	on := "*.*"
	switch {
	case g.Table != "":
		if err := checkName("table", g.Table); err != nil {
			return "", err
		}
		on = q(g.Database) + "." + q(g.Table)
	case g.Database != "":
		if err := checkName("database", g.Database); err != nil {
			return "", err
		}
		on = dialect.GrantDatabase(g.Database) + ".*"
	}
	s := "GRANT " + strings.Join(privs, ", ") + " ON " + on + " TO " + a.SQL()
	if g.GrantOption {
		s += " WITH GRANT OPTION"
	}
	return s, nil
}

// RoleSQL renders CREATE ROLE; MySQL roles have a host, MariaDB roles do not.
func RoleSQL(name string, mariadb bool) (string, error) {
	if name == "" || len([]rune(name)) > 80 || strings.ContainsRune(name, 0) {
		return "", bad("invalid role name %q", name)
	}
	if mariadb {
		return "CREATE ROLE " + dialect.QuoteString(name), nil
	}
	return "CREATE ROLE " + Account{User: name, Host: "%"}.SQL(), nil
}

// GrantRoleSQL gives a role to an account and makes it active at login, the way people expect a role to work.
func GrantRoleSQL(role Account, to Account, mariadb bool) ([]string, error) {
	if err := role.check(); err != nil {
		return nil, err
	}
	if err := to.check(); err != nil {
		return nil, err
	}
	r := role.SQL()
	if mariadb {
		r = dialect.QuoteString(role.User)
		return []string{"GRANT " + r + " TO " + to.SQL(), "SET DEFAULT ROLE " + r + " FOR " + to.SQL()}, nil
	}
	return []string{"GRANT " + r + " TO " + to.SQL(), "SET DEFAULT ROLE ALL TO " + to.SQL()}, nil
}
