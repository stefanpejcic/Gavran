// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"errors"
	"reflect"
	"testing"
)

func TestAccountSQL(t *testing.T) {
	a := Account{User: "o'brien", Host: "%"}
	run, shown, err := CreateUserSQL(a, `pa'ss\word`)
	if err != nil || run != `CREATE USER 'o\'brien'@'%' IDENTIFIED BY 'pa\'ss\\word'` || shown != `CREATE USER 'o\'brien'@'%' IDENTIFIED BY '********'` {
		t.Errorf("create %q %q %v", run, shown, err)
	}
	if run, _, _ := PasswordSQL(nil, "x", false); run != "ALTER USER CURRENT_USER() IDENTIFIED BY 'x'" {
		t.Errorf("own password %q", run)
	}
	if run, shown, _ := PasswordSQL(nil, "x", true); run != "SET PASSWORD = PASSWORD('x')" || shown != "SET PASSWORD = PASSWORD('********')" {
		t.Errorf("own password on MariaDB %q %q", run, shown)
	}
	if s, _ := AccountOptionSQL(a, "lock"); s != `ALTER USER 'o\'brien'@'%' ACCOUNT LOCK` {
		t.Errorf("lock %q", s)
	}
	if s, _ := RenameUserSQL(a, Account{User: "ob", Host: "localhost"}); s != `RENAME USER 'o\'brien'@'%' TO 'ob'@'localhost'` {
		t.Errorf("rename %q", s)
	}
	for _, err := range []error{
		func() error { _, _, err := CreateUserSQL(a, ""); return err }(),
		func() error { _, _, err := CreateUserSQL(Account{}, "x"); return err }(),
		func() error { _, err := AccountOptionSQL(a, "delete"); return err }(),
	} {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("want ErrInvalid, got %v", err)
		}
	}
}

func TestGrantSQL(t *testing.T) {
	a := Account{User: "u", Host: "%"}
	cases := []struct {
		g    Grant
		want string
	}{
		{Grant{Privileges: []string{"select", "INSERT"}, Database: "my_db"}, "GRANT SELECT, INSERT ON `my\\_db`.* TO 'u'@'%'"},
		{Grant{Privileges: []string{"ALL PRIVILEGES"}, GrantOption: true}, "GRANT ALL PRIVILEGES ON *.* TO 'u'@'%' WITH GRANT OPTION"},
		{Grant{Privileges: []string{"SELECT", "UPDATE"}, Database: "d", Table: "t`x", Columns: []string{"a", "b"}}, "GRANT SELECT (`a`, `b`), UPDATE (`a`, `b`) ON `d`.`t``x` TO 'u'@'%'"},
	}
	for _, tc := range cases {
		if got, err := GrantSQL(a, tc.g); err != nil || got != tc.want {
			t.Errorf("GrantSQL(%+v) = %q, %v; want %q", tc.g, got, err, tc.want)
		}
	}
	for _, g := range []Grant{
		{Privileges: []string{"SHUTDOWN"}, Database: "d"},
		{Privileges: []string{"DELETE"}, Database: "d", Table: "t", Columns: []string{"a"}},
		{Privileges: []string{"SELECT"}, Table: "t"},
		{Privileges: nil, Database: "d"},
		{Privileges: []string{"SELECT ON *.* TO x; --"}},
	} {
		if _, err := GrantSQL(a, g); !errors.Is(err, ErrInvalid) {
			t.Errorf("GrantSQL(%+v) error = %v", g, err)
		}
	}
}

func TestHostlessRole(t *testing.T) {
	r := Account{User: "r", Role: true}
	if s, _ := DropUserSQL(r); s != "DROP ROLE 'r'" {
		t.Errorf("drop %q", s)
	}
	if s, _ := GrantSQL(r, Grant{Privileges: []string{"SELECT"}, Database: "d"}); s != "GRANT SELECT ON `d`.* TO 'r'" {
		t.Errorf("grant %q", s)
	}
}

func TestRoleSQL(t *testing.T) {
	if s, _ := RoleSQL("app_read", false); s != "CREATE ROLE 'app_read'@'%'" {
		t.Errorf("mysql role %q", s)
	}
	if s, _ := RoleSQL("app_read", true); s != "CREATE ROLE 'app_read'" {
		t.Errorf("mariadb role %q", s)
	}
	r, u := Account{User: "app_read", Host: "%"}, Account{User: "u", Host: "%"}
	if s, _ := GrantRoleSQL(r, u, false); !reflect.DeepEqual(s, []string{"GRANT 'app_read'@'%' TO 'u'@'%'", "SET DEFAULT ROLE ALL TO 'u'@'%'"}) {
		t.Errorf("mysql grant role %q", s)
	}
	if s, _ := GrantRoleSQL(r, u, true); !reflect.DeepEqual(s, []string{"GRANT 'app_read' TO 'u'@'%'", "SET DEFAULT ROLE 'app_read' FOR 'u'@'%'"}) {
		t.Errorf("mariadb grant role %q", s)
	}
}
