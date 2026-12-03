// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// AccountInfo is one row of the account list. Role marks a role rather than a login.
type AccountInfo struct {
	User    string `json:"user"`
	Host    string `json:"host"`
	Locked  bool   `json:"locked"`
	Expired bool   `json:"expired"`
	Plugin  string `json:"plugin"`
	Role    bool   `json:"role"`
	// Password tells whether the account has one; Global sums up its global privileges, as SHOW GRANTS would name them
	Password bool   `json:"password"`
	Global   string `json:"global"`
	Grant    bool   `json:"grant"`
}

// Accounts lists accounts and roles; it needs SELECT on mysql.user, which the server checks.
func Accounts(ctx context.Context, db *sql.DB, srv dialect.Server) ([]AccountInfo, error) {
	// a MySQL role is an account that is locked and has no password; MariaDB marks its roles
	q := `SELECT User, Host, account_locked = 'Y', password_expired = 'Y', plugin, authentication_string = '' AND account_locked = 'Y' FROM mysql.user ORDER BY User, Host`
	if srv.Flavor == dialect.MariaDB {
		// MariaDB keeps these in the JSON of mysql.global_priv, where JSON_VALUE reads true as 1;
		// an expired password has its last change at 0
		q = `SELECT User, Host,
			COALESCE(JSON_VALUE(Priv, '$.account_locked'), '') IN ('true', '1'),
			COALESCE(JSON_VALUE(Priv, '$.password_last_changed'), '1') = '0',
			COALESCE(JSON_VALUE(Priv, '$.plugin'), ''),
			COALESCE(JSON_VALUE(Priv, '$.is_role'), '') IN ('true', '1')
			FROM mysql.global_priv ORDER BY User, Host`
	}
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccountInfo{}
	for rows.Next() {
		var a AccountInfo
		if err := rows.Scan(&a.User, &a.Host, &a.Locked, &a.Expired, &a.Plugin, &a.Role); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, addGlobals(ctx, db, out)
}

// addGlobals reads the privilege columns of mysql.user, which MariaDB keeps as a view of the same shape.
func addGlobals(ctx context.Context, db *sql.DB, list []AccountInfo) error {
	rows, err := db.QueryContext(ctx, "SELECT * FROM mysql.user")
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	at := map[[2]string]int{}
	for i, a := range list {
		at[[2]string{a.User, a.Host}] = i
	}
	raw := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	vals := make([]string, len(cols))
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		var user, host string
		password := false
		for i, c := range cols {
			vals[i] = raw[i].String
			switch strings.ToLower(c) {
			case "user":
				user = vals[i]
			case "host":
				host = vals[i]
			case "authentication_string", "password":
				password = password || vals[i] != ""
			}
		}
		i, ok := at[[2]string{user, host}]
		if !ok {
			continue
		}
		list[i].Global, list[i].Grant = GlobalPrivileges(cols, vals)
		list[i].Password = password
	}
	return rows.Err()
}

// privilege column names that do not read as the privilege once _priv is cut off
var privNames = map[string]string{
	"create_tmp_table": "CREATE TEMPORARY TABLES",
	"repl_slave":       "REPLICATION SLAVE",
	"repl_client":      "REPLICATION CLIENT",
	"show_db":          "SHOW DATABASES",
}

// GlobalPrivileges sums up the *_priv columns of a mysql.user row: ALL PRIVILEGES, USAGE or the list; Grant_priv is the grant option.
func GlobalPrivileges(cols, vals []string) (string, bool) {
	var have []string
	all, grant := true, false
	for i, c := range cols {
		name, ok := strings.CutSuffix(strings.ToLower(c), "_priv")
		if !ok {
			continue
		}
		yes := strings.EqualFold(vals[i], "Y")
		if name == "grant" {
			grant = yes
			continue
		}
		if !yes {
			all = false
			continue
		}
		if n, ok := privNames[name]; ok {
			have = append(have, n)
		} else {
			have = append(have, strings.ToUpper(strings.ReplaceAll(name, "_", " ")))
		}
	}
	switch {
	case len(have) == 0:
		return "USAGE", grant
	case all:
		return "ALL PRIVILEGES", grant
	}
	return strings.Join(have, ", "), grant
}

// GrantLine is one line of SHOW GRANTS, split so it can be revoked as a whole.
// Roles is set for a line that grants roles rather than privileges.
type GrantLine struct {
	Text        string `json:"text"`
	Privileges  string `json:"privileges"`
	On          string `json:"on"`
	Roles       bool   `json:"roles"`
	GrantOption bool   `json:"grantOption"`
	Revocable   bool   `json:"revocable"`
}

// indexOutside finds sep outside quotes and backticks, so names holding " ON " do not split a line.
func indexOutside(s, sep string) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && quote != '`' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '`' || c == '\'' || c == '"':
			quote = c
		case strings.HasPrefix(s[i:], sep):
			return i
		}
	}
	return -1
}

// ParseGrant splits a SHOW GRANTS line; lines that are not GRANT, such as SET DEFAULT ROLE, are not revocable.
func ParseGrant(line string) GrantLine {
	g := GrantLine{Text: line}
	rest, ok := strings.CutPrefix(line, "GRANT ")
	if !ok {
		return g
	}
	to := indexOutside(rest, " TO ")
	if to < 0 {
		return g
	}
	tail := rest[to:]
	g.GrantOption = strings.HasSuffix(tail, " WITH GRANT OPTION") || strings.Contains(tail, " WITH GRANT OPTION ")
	head := rest[:to]
	if on := indexOutside(head, " ON "); on >= 0 {
		g.Privileges, g.On = head[:on], head[on+len(" ON "):]
		g.Revocable = g.Privileges != "USAGE"
	} else {
		g.Privileges, g.Roles, g.Revocable = head, true, true
	}
	return g
}

// Grants reads SHOW GRANTS for an account.
func Grants(ctx context.Context, db *sql.DB, account string) ([]GrantLine, error) {
	//nolint:gosec // the account comes from ddl.Account.SQL, which quotes both parts
	rows, err := db.QueryContext(ctx, "SHOW GRANTS FOR "+account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GrantLine{}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		out = append(out, ParseGrant(line))
	}
	return out, rows.Err()
}
