// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
)

// itTargets reads GAVRAN_IT_SERVERS, a comma list of host:port from the e2e stack; without it the tests skip.
func itTargets(t *testing.T) []dbx.Target {
	t.Helper()
	v := os.Getenv("GAVRAN_IT_SERVERS")
	if v == "" {
		t.Skip("GAVRAN_IT_SERVERS not set")
	}
	var out []dbx.Target
	for _, a := range strings.Split(v, ",") {
		h, p, err := net.SplitHostPort(strings.TrimSpace(a))
		if err != nil {
			t.Fatal(err)
		}
		port, _ := strconv.Atoi(p)
		out = append(out, dbx.Target{Host: h, Port: port})
	}
	return out
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func TestIntegrationTempUserScope(t *testing.T) {
	for _, target := range itTargets(t) {
		t.Run(target.Addr(), func(t *testing.T) {
			ctx := context.Background()
			c := &dbx.Connector{TLS: config.TLSNone}
			admin, err := c.Open(ctx, target, "gavran_sso", envOr("E2E_SSO_ADMIN_PASSWORD", "sso-admin-e2e-only"))
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close()

			exp := time.Now().Add(time.Hour)
			user, pw, err := CreateTempUser(ctx, admin, []string{"shop", "sso_a_b"}, "ALL PRIVILEGES", exp)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = DropTempUser(ctx, admin, user) }()

			db, err := c.Open(ctx, target, user, pw)
			if err != nil {
				t.Fatalf("temp login: %v", err)
			}
			defer db.Close()

			dbs := queryStrings(t, db, "SHOW DATABASES")
			for _, d := range dbs {
				// MySQL lists performance_schema to every account
				if d != "information_schema" && d != "performance_schema" && d != "shop" && d != "sso_a_b" {
					t.Errorf("SHOW DATABASES reveals %q (all: %v)", d, dbs)
				}
			}
			var body string
			if err := db.QueryRowContext(ctx, "SELECT body FROM sso_a_b.notes WHERE id = 1").Scan(&body); err != nil || body != "in scope" {
				t.Errorf("in-scope read: %q %v", body, err)
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO shop.audit_log (message) VALUES ('temp user write')"); err != nil {
				t.Errorf("in-scope write: %v", err)
			}
			for _, q := range []string{
				"SELECT body FROM sso_axb.secrets",
				"SELECT * FROM edge_cases.emoji",
				"SELECT * FROM mysql.user",
				"CREATE DATABASE gv_escape_attempt",
				"GRANT SELECT ON shop.* TO 'alice'@'%'",
				"CREATE USER 'gv_x'@'%' IDENTIFIED BY 'x'",
			} {
				if _, err := db.ExecContext(ctx, q); err == nil {
					t.Errorf("out of scope allowed: %s", q)
				}
			}

			if err := DropTempUser(ctx, admin, user); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Open(ctx, target, user, pw); !errors.Is(err, dbx.ErrInvalidCredentials) {
				t.Errorf("login after drop: %v", err)
			}
		})
	}
}

func TestIntegrationSweep(t *testing.T) {
	for _, target := range itTargets(t) {
		t.Run(target.Addr(), func(t *testing.T) {
			ctx := context.Background()
			c := &dbx.Connector{TLS: config.TLSNone}
			admin, err := c.Open(ctx, target, "gavran_sso", envOr("E2E_SSO_ADMIN_PASSWORD", "sso-admin-e2e-only"))
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close()

			now := time.Now()
			old, _, err := CreateTempUser(ctx, admin, []string{"shop"}, "SELECT", now.Add(-time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			fresh, _, err := CreateTempUser(ctx, admin, []string{"shop"}, "SELECT", now.Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = DropTempUser(ctx, admin, fresh) }()

			n, err := SweepTempUsers(ctx, admin, now)
			if err != nil || n < 1 {
				t.Fatalf("sweep %d %v", n, err)
			}
			left := queryStrings(t, admin, "SELECT User FROM mysql.user WHERE User LIKE 'gv\\_%'")
			if contains(left, old) || !contains(left, fresh) {
				t.Errorf("left after sweep: %v (old %s, fresh %s)", left, old, fresh)
			}
		})
	}
}

func queryStrings(t *testing.T, db *sql.DB, q string) []string {
	t.Helper()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestIntegrationTempRolePG(t *testing.T) {
	v := os.Getenv("GAVRAN_IT_PG_SERVERS")
	if v == "" {
		t.Skip("GAVRAN_IT_PG_SERVERS not set")
	}
	for _, a := range strings.Split(v, ",") {
		h, p, _ := net.SplitHostPort(strings.TrimSpace(a))
		port, _ := strconv.Atoi(p)
		target := dbx.Target{Host: h, Port: port, Engine: config.EnginePostgres}
		t.Run(a, func(t *testing.T) {
			ctx := context.Background()
			c := &dbx.Connector{TLS: config.TLSNone}
			pw := envOr("E2E_PASSWORD", "user-e2e-only")
			admin, err := c.Open(ctx, target, "gavran_sso", pw)
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close()

			// the owner's databases must all be listed, and share one owner
			for _, dbs := range [][]string{{"shop"}, {"panel_site", "shop"}, {}} {
				if _, _, err := CreateTempRolePG(ctx, admin, dbs, time.Now().Add(time.Hour)); !errors.Is(err, ErrSSOScope) {
					t.Errorf("%v: %v", dbs, err)
				}
			}
			user, tpw, err := CreateTempRolePG(ctx, admin, []string{"panel_site"}, time.Now().Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = DropTempRolePG(ctx, admin, user) }()

			in := target
			in.Database = "panel_site"
			db, err := c.Open(ctx, in, user, tpw)
			if err != nil {
				t.Fatalf("temp login: %v", err)
			}
			var who string
			if err := db.QueryRowContext(ctx, "SELECT current_user").Scan(&who); err != nil || who != "panel_owner" {
				t.Errorf("acts as %q %v", who, err)
			}
			// what it creates belongs to the owner, so dropping the role leaves it behind
			if _, err := db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS notes (id int)"); err != nil {
				t.Errorf("create in scope: %v", err)
			}
			out := target
			out.Database = "shop"
			if o, err := c.Open(ctx, out, user, tpw); err == nil {
				if err := o.PingContext(ctx); err == nil {
					t.Error("reached shop")
				}
				o.Close()
			}
			db.Close()

			if err := DropTempRolePG(ctx, admin, user); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Open(ctx, in, user, tpw); !errors.Is(err, dbx.ErrInvalidCredentials) {
				t.Errorf("login after drop: %v", err)
			}

			// an expired role is swept
			old, _, err := CreateTempRolePG(ctx, admin, []string{"panel_site"}, time.Now().Add(-time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			if n, err := SweepTempRolesPG(ctx, admin, time.Now()); err != nil || n < 1 {
				t.Errorf("sweep %d %v", n, err)
			}
			var left int
			_ = admin.QueryRowContext(ctx, "SELECT count(*) FROM pg_roles WHERE rolname = $1", old).Scan(&left)
			if left != 0 {
				t.Error("expired role left")
			}
		})
	}
}
