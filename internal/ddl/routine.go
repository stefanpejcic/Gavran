// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Param is a routine parameter; Mode (IN, OUT, INOUT) applies to procedures only.
type Param struct {
	Mode string `json:"mode"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Routine defines a stored procedure or function. Body is SQL the user wrote and runs as them.
type Routine struct {
	Type          string  `json:"type"`
	Name          string  `json:"name"`
	Params        []Param `json:"params"`
	Returns       string  `json:"returns"`
	Body          string  `json:"body"`
	Deterministic bool    `json:"deterministic"`
	DataAccess    string  `json:"dataAccess"`
	Security      string  `json:"security"`
	Comment       string  `json:"comment"`
}

var (
	routineTypes = map[string]bool{"PROCEDURE": true, "FUNCTION": true}
	paramModes   = map[string]bool{"IN": true, "OUT": true, "INOUT": true}
	dataAccess   = map[string]bool{"CONTAINS SQL": true, "NO SQL": true, "READS SQL DATA": true, "MODIFIES SQL DATA": true}
)

// RoutineType checks a routine type and returns it as SQL spells it.
func RoutineType(s string) (string, error) {
	t := strings.ToUpper(s)
	if !routineTypes[t] {
		return "", bad("unknown routine type %q", s)
	}
	return t, nil
}

// RoutineSQL renders CREATE PROCEDURE or CREATE FUNCTION.
func RoutineSQL(db string, r Routine) (string, error) {
	typ, err := RoutineType(r.Type)
	if err != nil {
		return "", err
	}
	if err := checkName("routine", r.Name); err != nil {
		return "", err
	}
	params := make([]string, len(r.Params))
	for i, p := range r.Params {
		if err := checkName("parameter", p.Name); err != nil {
			return "", err
		}
		t, err := NormalizeType(p.Type)
		if err != nil {
			return "", err
		}
		s := q(p.Name) + " " + t
		mode := strings.ToUpper(p.Mode)
		switch {
		case typ == "FUNCTION" && mode != "" && mode != "IN":
			return "", bad("function parameters are always IN")
		case typ == "PROCEDURE" && mode != "":
			if !paramModes[mode] {
				return "", bad("unknown parameter mode %q", p.Mode)
			}
			s = mode + " " + s
		}
		params[i] = s
	}
	head := "CREATE " + typ + " " + table(db, r.Name) + "(" + strings.Join(params, ", ") + ")"
	if typ == "FUNCTION" {
		t, err := NormalizeType(r.Returns)
		if err != nil {
			return "", bad("a function needs a return type")
		}
		head += " RETURNS " + t
	}
	var traits []string
	if r.Deterministic {
		traits = append(traits, "DETERMINISTIC")
	}
	if a := strings.ToUpper(r.DataAccess); a != "" {
		if !dataAccess[a] {
			return "", bad("unknown data access %q", r.DataAccess)
		}
		traits = append(traits, a)
	}
	if s := strings.ToUpper(r.Security); s != "" {
		if !viewSecurity[s] {
			return "", bad("unknown SQL security %q", r.Security)
		}
		traits = append(traits, "SQL SECURITY "+s)
	}
	if r.Comment != "" {
		traits = append(traits, "COMMENT "+dialect.QuoteString(r.Comment))
	}
	// a body is sent as one statement, so no DELIMITER is needed and a trailing semicolon would end it early
	body := strings.TrimRight(strings.TrimSpace(r.Body), "; \t\r\n")
	if body == "" {
		return "", bad("the routine needs a body")
	}
	out := head + "\n"
	if len(traits) > 0 {
		out += strings.Join(traits, " ") + "\n"
	}
	return out + body, nil
}

// DropRoutineSQL renders DROP PROCEDURE or DROP FUNCTION.
func DropRoutineSQL(db, typ, name string) (string, error) {
	t, err := RoutineType(typ)
	if err != nil {
		return "", err
	}
	if err := checkName("routine", name); err != nil {
		return "", err
	}
	return "DROP " + t + " " + table(db, name), nil
}
