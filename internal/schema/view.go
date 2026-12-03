// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"regexp"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// ViewInfo is a view's definition, split into the parts the edit form shows.
type ViewInfo struct {
	Definition  string `json:"definition"`
	Algorithm   string `json:"algorithm"`
	Security    string `json:"security"`
	CheckOption string `json:"checkOption"`
	Definer     string `json:"definer"`
}

var (
	ident      = "`(?:[^`]|``)*`"
	viewHead   = regexp.MustCompile(`(?s)^CREATE\s+(?:ALGORITHM=(\w+)\s+)?(?:DEFINER=(` + ident + `@` + ident + `|\S+)\s+)?(?:SQL SECURITY (\w+)\s+)?VIEW\s+` + ident + `(?:\.` + ident + `)?\s+AS\s+`)
	viewChecks = regexp.MustCompile(`\s+WITH (CASCADED|LOCAL) CHECK OPTION$`)
)

// ParseCreateView splits the statement SHOW CREATE VIEW returns.
func ParseCreateView(stmt string) ViewInfo {
	var v ViewInfo
	m := viewHead.FindStringSubmatchIndex(stmt)
	if m == nil {
		return ViewInfo{Definition: stmt}
	}
	part := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return stmt[m[2*i]:m[2*i+1]]
	}
	v.Algorithm, v.Definer, v.Security = part(1), part(2), part(3)
	body := stmt[m[1]:]
	// the server writes the check option last, after the SELECT, so only a trailing one counts
	if c := viewChecks.FindStringSubmatchIndex(body); c != nil {
		v.CheckOption = body[c[2]:c[3]]
		body = body[:c[0]]
	}
	v.Definition = strings.TrimSpace(body)
	return v
}

// View reads a view's definition; it needs the SHOW VIEW privilege, as in the mysql client.
func View(ctx context.Context, db *sql.DB, database, name string) (ViewInfo, error) {
	var n, stmt, cs, coll string
	//nolint:gosec // both names are quoted by the one quoting helper
	err := db.QueryRowContext(ctx, "SHOW CREATE VIEW "+dialect.QuoteIdent(database)+"."+dialect.QuoteIdent(name)).Scan(&n, &stmt, &cs, &coll)
	if err != nil {
		return ViewInfo{}, err
	}
	return ParseCreateView(stmt), nil
}
