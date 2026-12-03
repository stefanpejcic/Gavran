// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import "strings"

// View defines a view. Definition is the SELECT, which runs as the logged-in user like any SQL they type.
type View struct {
	Name        string `json:"name"`
	Definition  string `json:"definition"`
	Algorithm   string `json:"algorithm"`
	Security    string `json:"security"`
	CheckOption string `json:"checkOption"`
}

var (
	viewAlgorithms = map[string]bool{"UNDEFINED": true, "MERGE": true, "TEMPTABLE": true}
	viewSecurity   = map[string]bool{"DEFINER": true, "INVOKER": true}
	viewChecks     = map[string]bool{"CASCADED": true, "LOCAL": true}
)

// ViewSQL renders CREATE VIEW, or CREATE OR REPLACE VIEW to change one that exists.
func ViewSQL(db string, v View, replace bool) (string, error) {
	if err := checkName("view", v.Name); err != nil {
		return "", err
	}
	// a trailing semicolon is how people end a SELECT, but it would end the statement early
	def := strings.TrimRight(strings.TrimSpace(v.Definition), "; \t\r\n")
	if def == "" {
		return "", bad("the view needs a SELECT")
	}
	b := strings.Builder{}
	b.WriteString("CREATE ")
	if replace {
		b.WriteString("OR REPLACE ")
	}
	if a := strings.ToUpper(v.Algorithm); a != "" {
		if !viewAlgorithms[a] {
			return "", bad("unknown algorithm %q", v.Algorithm)
		}
		b.WriteString("ALGORITHM=" + a + " ")
	}
	if s := strings.ToUpper(v.Security); s != "" {
		if !viewSecurity[s] {
			return "", bad("unknown SQL security %q", v.Security)
		}
		b.WriteString("SQL SECURITY " + s + " ")
	}
	b.WriteString("VIEW " + table(db, v.Name) + " AS " + def)
	if c := strings.ToUpper(v.CheckOption); c != "" {
		if !viewChecks[c] {
			return "", bad("unknown check option %q", v.CheckOption)
		}
		b.WriteString(" WITH " + c + " CHECK OPTION")
	}
	return b.String(), nil
}
