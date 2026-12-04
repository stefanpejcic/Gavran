// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import "testing"

func TestPGRoles(t *testing.T) {
	run, shown, err := PGCreateRoleSQL(`dave"x`, "it's", true)
	if err != nil || run != `CREATE ROLE "dave""x" WITH LOGIN PASSWORD 'it''s'` || shown != `CREATE ROLE "dave""x" WITH LOGIN PASSWORD '********'` {
		t.Errorf("%q %q %v", run, shown, err)
	}
	if run, _, _ := PGCreateRoleSQL("readers", "", false); run != `CREATE ROLE "readers"` {
		t.Errorf("group role %q", run)
	}
	if _, _, err := PGCreateRoleSQL("dave", "", true); err == nil {
		t.Error("a user without a password accepted")
	}
	if run, _, _ := PGPasswordSQL("", "p"); run != `ALTER ROLE CURRENT_USER WITH PASSWORD 'p'` {
		t.Errorf("own password %q", run)
	}
	for want, f := range map[string]func() (string, error){
		`ALTER ROLE "d" WITH NOLOGIN`:           func() (string, error) { return PGRoleOptionSQL("d", "lock") },
		`ALTER ROLE "d" WITH VALID UNTIL 'now'`: func() (string, error) { return PGRoleOptionSQL("d", "expire") },
		`ALTER ROLE "d" RENAME TO "e"`:          func() (string, error) { return PGRenameRoleSQL("d", "e") },
		`DROP ROLE "d"`:                         func() (string, error) { return PGDropRoleSQL("d") },
		`GRANT "readers" TO "d"`:                func() (string, error) { return PGGrantRoleSQL("readers", "d") },
	} {
		if got, err := f(); err != nil || got != want {
			t.Errorf("got %q %v, want %q", got, err, want)
		}
	}
	cases := []struct {
		g        Grant
		want, db string
	}{
		{Grant{Privileges: []string{"createdb", "LOGIN"}}, `ALTER ROLE "d" WITH CREATEDB LOGIN`, ""},
		{Grant{Privileges: []string{"CONNECT"}, Database: "shop", GrantOption: true}, `GRANT CONNECT ON DATABASE "shop" TO "d" WITH GRANT OPTION`, ""},
		{Grant{Privileges: []string{"USAGE"}, Database: "shop", Schema: "reports"}, `GRANT USAGE ON SCHEMA "reports" TO "d"`, "shop"},
		{Grant{Privileges: []string{"SELECT", "DELETE"}, Database: "shop", Table: "customers"}, `GRANT SELECT, DELETE ON TABLE "public"."customers" TO "d"`, "shop"},
		{Grant{Privileges: []string{"UPDATE"}, Database: "shop", Schema: "reports", Table: "daily_sales", Columns: []string{"total"}}, `GRANT UPDATE ("total") ON TABLE "reports"."daily_sales" TO "d"`, "shop"},
	}
	for _, c := range cases {
		got, db, err := PGGrantSQL("d", c.g)
		if err != nil || got != c.want || db != c.db {
			t.Errorf("%+v: got %q in %q, %v", c.g, got, db, err)
		}
	}
	for _, g := range []Grant{{Privileges: []string{"SELECT"}, Database: "shop"}, {Privileges: []string{"DELETE"}, Database: "shop", Table: "t", Columns: []string{"c"}}, {Database: "shop"}} {
		if _, _, err := PGGrantSQL("d", g); err == nil {
			t.Errorf("%+v accepted", g)
		}
	}
}
