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

func TestGlobalPrivileges(t *testing.T) {
	cols := []string{"Host", "User", "Select_priv", "Insert_priv", "Create_tmp_table_priv", "Repl_slave_priv", "Show_db_priv", "Grant_priv", "max_questions"}
	for _, tc := range []struct {
		vals  []string
		want  string
		grant bool
	}{
		{[]string{"%", "a", "N", "N", "N", "N", "N", "N", "0"}, "USAGE", false},
		{[]string{"%", "a", "Y", "Y", "Y", "Y", "Y", "Y", "0"}, "ALL PRIVILEGES", true},
		{[]string{"%", "a", "Y", "N", "Y", "Y", "Y", "N", "0"}, "SELECT, CREATE TEMPORARY TABLES, REPLICATION SLAVE, SHOW DATABASES", false},
	} {
		got, grant := GlobalPrivileges(cols, tc.vals)
		if got != tc.want || grant != tc.grant {
			t.Errorf("%v: %q %v", tc.vals, got, grant)
		}
	}
}

func TestPrivilegeSet(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		grant    bool
	}{
		{"Select,Insert,Grant", "SELECT, INSERT", true},
		{"Select,Insert,Update,Delete,Create,Drop,References,Index,Alter,Create View,Show view,Trigger", "ALL PRIVILEGES", false},
		{"", "USAGE", false},
		{"Delete versioning rows", "DELETE VERSIONING ROWS", false},
	} {
		got, grant := privilegeSet(tc.in, tablePrivilegeCount)
		if got != tc.want || grant != tc.grant {
			t.Errorf("%q: %q %v", tc.in, got, grant)
		}
	}
}
