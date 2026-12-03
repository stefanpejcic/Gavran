// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"errors"
	"testing"
)

func TestRoutineSQL(t *testing.T) {
	cases := []struct {
		r    Routine
		want string
	}{
		{Routine{Type: "procedure", Name: "p", Body: "SELECT 1;"}, "CREATE PROCEDURE `d`.`p`()\nSELECT 1"},
		{Routine{Type: "PROCEDURE", Name: "add`it", Params: []Param{{Mode: "in", Name: "a", Type: "INT"}, {Mode: "OUT", Name: "b c", Type: "varchar(20)"}},
			Body: "BEGIN\n  SET b = CONCAT(a, '!');\nEND", Deterministic: true, DataAccess: "no sql", Security: "invoker", Comment: "it's"},
			"CREATE PROCEDURE `d`.`add``it`(IN `a` int, OUT `b c` varchar(20))\nDETERMINISTIC NO SQL SQL SECURITY INVOKER COMMENT 'it\\'s'\nBEGIN\n  SET b = CONCAT(a, '!');\nEND"},
		{Routine{Type: "function", Name: "f", Params: []Param{{Name: "x", Type: "decimal(10,2)"}}, Returns: "DECIMAL(12,2)", Body: "RETURN x * 2", Deterministic: true},
			"CREATE FUNCTION `d`.`f`(`x` decimal(10,2)) RETURNS decimal(12,2)\nDETERMINISTIC\nRETURN x * 2"},
	}
	for _, tc := range cases {
		got, err := RoutineSQL("d", tc.r)
		if err != nil || got != tc.want {
			t.Errorf("RoutineSQL(%+v)\n got %q, %v\nwant %q", tc.r, got, err, tc.want)
		}
	}
	for _, r := range []Routine{
		{Type: "trigger", Name: "x", Body: "SELECT 1"},
		{Type: "procedure", Name: "", Body: "SELECT 1"},
		{Type: "procedure", Name: "p", Body: " ;; "},
		{Type: "procedure", Name: "p", Body: "SELECT 1", Params: []Param{{Mode: "both", Name: "a", Type: "int"}}},
		{Type: "procedure", Name: "p", Body: "SELECT 1", Params: []Param{{Name: "a", Type: "int); DROP TABLE t; --"}}},
		{Type: "function", Name: "f", Body: "RETURN 1"},
		{Type: "function", Name: "f", Returns: "int", Body: "RETURN 1", Params: []Param{{Mode: "OUT", Name: "a", Type: "int"}}},
		{Type: "procedure", Name: "p", Body: "SELECT 1", DataAccess: "ALL SQL"},
	} {
		if _, err := RoutineSQL("d", r); !errors.Is(err, ErrInvalid) {
			t.Errorf("RoutineSQL(%+v) error = %v, want ErrInvalid", r, err)
		}
	}
	if s, err := DropRoutineSQL("d", "function", "f`"); err != nil || s != "DROP FUNCTION `d`.`f```" {
		t.Errorf("DropRoutineSQL = %q, %v", s, err)
	}
}
