// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

// RoutineParam is a parameter of a stored routine.
type RoutineParam struct {
	Mode string `json:"mode"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Routine is a stored procedure or function, shaped like the definition the edit form sends back.
// Body is null when the account may run the routine but not read it.
type Routine struct {
	Name          string         `json:"name"`
	Type          string         `json:"type"`
	Returns       string         `json:"returns"`
	Definer       string         `json:"definer"`
	Created       string         `json:"created"`
	Modified      string         `json:"modified"`
	Comment       string         `json:"comment"`
	Deterministic bool           `json:"deterministic"`
	DataAccess    string         `json:"dataAccess"`
	Security      string         `json:"security"`
	Body          *string        `json:"body,omitempty"`
	Params        []RoutineParam `json:"params,omitempty"`
}

// ErrNoRoutine is returned when the routine does not exist or the account cannot see it.
var ErrNoRoutine = errors.New("schema: no such routine")

// the server adds the charset to text types, which the type field of the form does not take
var dtdCharset = regexp.MustCompile(`(?i)\s+(CHARSET|CHARACTER SET)\s+\w+(\s+COLLATE\s+\w+)?$`)

func cleanType(s string) string { return dtdCharset.ReplaceAllString(strings.TrimSpace(s), "") }

const routineCols = `ROUTINE_NAME, ROUTINE_TYPE, COALESCE(DTD_IDENTIFIER, ''), DEFINER, CAST(CREATED AS CHAR), CAST(LAST_ALTERED AS CHAR),
	ROUTINE_COMMENT, IS_DETERMINISTIC, SQL_DATA_ACCESS, SECURITY_TYPE, ROUTINE_DEFINITION`

func scanRoutine(sc interface{ Scan(...any) error }) (Routine, error) {
	var r Routine
	var det string
	var body sql.NullString
	if err := sc.Scan(&r.Name, &r.Type, &r.Returns, &r.Definer, &r.Created, &r.Modified, &r.Comment, &det, &r.DataAccess, &r.Security, &body); err != nil {
		return r, err
	}
	r.Returns = cleanType(r.Returns)
	r.Deterministic = det == "YES"
	if body.Valid {
		r.Body = &body.String
	}
	return r, nil
}

// Routines lists the procedures and functions of a database the account can see.
func Routines(ctx context.Context, db *sql.DB, database string) ([]Routine, error) {
	//nolint:gosec // routineCols is a constant column list
	rows, err := db.QueryContext(ctx, "SELECT "+routineCols+" FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ? ORDER BY ROUTINE_TYPE DESC, ROUTINE_NAME", database)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Routine{}
	for rows.Next() {
		r, err := scanRoutine(rows)
		if err != nil {
			return nil, err
		}
		// the list does not need the bodies, which can be long
		r.Body = nil
		out = append(out, r)
	}
	return out, rows.Err()
}

// RoutineDetail reads one routine with its parameters and body.
func RoutineDetail(ctx context.Context, db *sql.DB, database, typ, name string) (Routine, error) {
	//nolint:gosec // routineCols is a constant column list
	r, err := scanRoutine(db.QueryRowContext(ctx, "SELECT "+routineCols+" FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = ? AND ROUTINE_NAME = ?", database, typ, name))
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNoRoutine
	}
	if err != nil {
		return r, err
	}
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(PARAMETER_MODE, ''), PARAMETER_NAME, DTD_IDENTIFIER FROM information_schema.PARAMETERS
		WHERE SPECIFIC_SCHEMA = ? AND ROUTINE_TYPE = ? AND SPECIFIC_NAME = ? AND ORDINAL_POSITION > 0 ORDER BY ORDINAL_POSITION`, database, typ, name)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	r.Params = []RoutineParam{}
	for rows.Next() {
		var p RoutineParam
		if err := rows.Scan(&p.Mode, &p.Name, &p.Type); err != nil {
			return r, err
		}
		p.Type = cleanType(p.Type)
		if typ == "FUNCTION" {
			p.Mode = ""
		}
		r.Params = append(r.Params, p)
	}
	return r, rows.Err()
}
