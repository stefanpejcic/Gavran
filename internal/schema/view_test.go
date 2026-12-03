// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import "testing"

func TestParseCreateView(t *testing.T) {
	cases := []struct {
		in   string
		want ViewInfo
	}{
		{"CREATE ALGORITHM=UNDEFINED DEFINER=`alice`@`%` SQL SECURITY DEFINER VIEW `v` AS select `t`.`a` AS `a` from `t`",
			ViewInfo{Definition: "select `t`.`a` AS `a` from `t`", Algorithm: "UNDEFINED", Security: "DEFINER", Definer: "`alice`@`%`"}},
		{"CREATE ALGORITHM=MERGE DEFINER=`bob`@`localhost` SQL SECURITY INVOKER VIEW `we``ird AS x` AS select 1 AS `1` WITH LOCAL CHECK OPTION",
			ViewInfo{Definition: "select 1 AS `1`", Algorithm: "MERGE", Security: "INVOKER", CheckOption: "LOCAL", Definer: "`bob`@`localhost`"}},
		{"CREATE VIEW `d`.`v` AS select 'WITH CASCADED CHECK OPTION' AS `x` WITH CASCADED CHECK OPTION",
			ViewInfo{Definition: "select 'WITH CASCADED CHECK OPTION' AS `x`", CheckOption: "CASCADED"}},
	}
	for _, tc := range cases {
		if got := ParseCreateView(tc.in); got != tc.want {
			t.Errorf("ParseCreateView(%q)\n got %+v\nwant %+v", tc.in, got, tc.want)
		}
	}
}

func TestCleanType(t *testing.T) {
	for in, want := range map[string]string{
		"varchar(20) CHARSET utf8mb4 COLLATE utf8mb4_0900_ai_ci": "varchar(20)",
		"text CHARSET latin1":           "text",
		"int":                           "int",
		"decimal(10,2) ":                "decimal(10,2)",
		"enum('a','b') CHARSET utf8mb4": "enum('a','b')",
	} {
		if got := cleanType(in); got != want {
			t.Errorf("cleanType(%q) = %q, want %q", in, got, want)
		}
	}
}
