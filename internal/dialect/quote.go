// SPDX-License-Identifier: GPL-3.0-or-later

// Package dialect holds what differs between MySQL and MariaDB, and the one place SQL text is quoted.
package dialect

import (
	"strconv"
	"strings"
)

// QuoteIdent quotes a database, table or column name; every identifier in generated SQL goes through here.
func QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

var stringEscaper = strings.NewReplacer(
	`\`, `\\`,
	`'`, `\'`,
	`"`, `\"`,
	"\x00", `\0`,
	"\n", `\n`,
	"\r", `\r`,
	"\x1a", `\Z`,
)

// QuoteString makes a string literal for the few statements that take no placeholders, such as CREATE USER.
// Only for values Gavran generates or validates itself: with NO_BACKSLASH_ESCAPES a backslash would read differently.
func QuoteString(s string) string {
	return "'" + stringEscaper.Replace(s) + "'"
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`)

// EscapeLike escapes LIKE wildcards so s matches only itself.
func EscapeLike(s string) string {
	return likeEscaper.Replace(s)
}

// GrantDatabase quotes a database name for GRANT ... ON db.*, where _ and % are wildcards that would widen the grant.
func GrantDatabase(name string) string {
	return QuoteIdent(EscapeLike(name))
}

// QuoteIdentPG quotes a PostgreSQL name: double quotes, a double quote inside doubled.
func QuoteIdentPG(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// QuotePG makes a PostgreSQL string literal for SQL shown to people; with standard_conforming_strings a backslash is just a backslash.
func QuotePG(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// Dollar turns the ? placeholders of generated SQL into PostgreSQL's $1, $2..., leaving quoted names and strings alone.
func Dollar(sql string) string {
	var b strings.Builder
	n := 0
	var quote byte
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '?':
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}
