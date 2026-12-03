// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"errors"
	"testing"
)

func TestViewSQL(t *testing.T) {
	cases := []struct {
		v       View
		replace bool
		want    string
	}{
		{View{Name: "v", Definition: "SELECT 1"}, false, "CREATE VIEW `d`.`v` AS SELECT 1"},
		{View{Name: "v`x", Definition: "  select a from t;; \n"}, false, "CREATE VIEW `d`.`v``x` AS select a from t"},
		{View{Name: "v", Definition: "SELECT * FROM t WHERE a > 1", Algorithm: "merge", Security: "invoker", CheckOption: "local"}, true,
			"CREATE OR REPLACE ALGORITHM=MERGE SQL SECURITY INVOKER VIEW `d`.`v` AS SELECT * FROM t WHERE a > 1 WITH LOCAL CHECK OPTION"},
		{View{Name: "v", Definition: "SELECT 1", Algorithm: "UNDEFINED", Security: "DEFINER", CheckOption: "CASCADED"}, false,
			"CREATE ALGORITHM=UNDEFINED SQL SECURITY DEFINER VIEW `d`.`v` AS SELECT 1 WITH CASCADED CHECK OPTION"},
	}
	for _, tc := range cases {
		got, err := ViewSQL("d", tc.v, tc.replace)
		if err != nil || got != tc.want {
			t.Errorf("ViewSQL(%+v) = %q, %v; want %q", tc.v, got, err, tc.want)
		}
	}
	for _, v := range []View{
		{Name: "", Definition: "SELECT 1"},
		{Name: "v", Definition: " ; "},
		{Name: "v", Definition: "SELECT 1", Algorithm: "FAST"},
		{Name: "v", Definition: "SELECT 1", Security: "nobody"},
		{Name: "v", Definition: "SELECT 1", CheckOption: "always"},
	} {
		if _, err := ViewSQL("d", v, false); !errors.Is(err, ErrInvalid) {
			t.Errorf("ViewSQL(%+v) error = %v, want ErrInvalid", v, err)
		}
	}
}
