// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import "testing"

func TestParseGrant(t *testing.T) {
	cases := []struct {
		in   string
		want GrantLine
	}{
		{"GRANT USAGE ON *.* TO `u`@`%`", GrantLine{Privileges: "USAGE", On: "*.*"}},
		{"GRANT SELECT, INSERT ON `shop`.* TO `u`@`%` WITH GRANT OPTION", GrantLine{Privileges: "SELECT, INSERT", On: "`shop`.*", GrantOption: true, Revocable: true}},
		{"GRANT SELECT (`a ON b`, `c`) ON `d`.`t TO x` TO 'u'@'%'", GrantLine{Privileges: "SELECT (`a ON b`, `c`)", On: "`d`.`t TO x`", Revocable: true}},
		{"GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost` IDENTIFIED BY PASSWORD '*AB' WITH GRANT OPTION", GrantLine{Privileges: "ALL PRIVILEGES", On: "*.*", GrantOption: true, Revocable: true}},
		{"GRANT `r1`@`%`,`r2`@`%` TO `u`@`%`", GrantLine{Privileges: "`r1`@`%`,`r2`@`%`", Roles: true, Revocable: true}},
		{"SET DEFAULT ROLE `r` FOR `u`@`%`", GrantLine{}},
	}
	for _, tc := range cases {
		tc.want.Text = tc.in
		if got := ParseGrant(tc.in); got != tc.want {
			t.Errorf("ParseGrant(%q)\n got %+v\nwant %+v", tc.in, got, tc.want)
		}
	}
}
