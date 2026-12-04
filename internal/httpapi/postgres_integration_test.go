// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
)

// itPGServer serves the PostgreSQL servers of GAVRAN_IT_PG_SERVERS in list mode, named by host:port.
func itPGServer(t *testing.T) (*Options, []string) {
	t.Helper()
	v := os.Getenv("GAVRAN_IT_PG_SERVERS")
	if v == "" {
		t.Skip("GAVRAN_IT_PG_SERVERS not set")
	}
	var servers []config.Server
	var names []string
	for _, a := range strings.Split(v, ",") {
		h, p, _ := net.SplitHostPort(strings.TrimSpace(a))
		port, _ := strconv.Atoi(p)
		servers = append(servers, config.Server{Name: a, Host: h, Port: port, Engine: config.EnginePostgres})
		names = append(names, a)
	}
	pool := dbx.NewPool(time.Minute)
	t.Cleanup(pool.Close)
	return &Options{
		Static: testFS, Codec: testCodec(t), Opener: &dbx.Connector{TLS: config.TLSNone}, Pool: pool,
		Mode: config.ModeList, Servers: servers, SessionTTL: time.Hour,
	}, names
}

func pgLogin(t *testing.T, o *Options, name, user string) *client {
	t.Helper()
	h := New(*o)
	cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":%q,"password":%q}`, name, user, itPassword()))
	return &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
}

func TestIntegrationPostgresLogin(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			var srv struct {
				Server struct {
					Flavor string
					Major  int
				}
				Name, Account string
			}
			if code := c.do("GET", "/api/server", "", &srv); code != 200 || srv.Server.Flavor != "postgresql" || srv.Name != "PostgreSQL" || srv.Server.Major < 16 || srv.Account != "alice" {
				t.Fatalf("server %d %+v", code, srv)
			}
			var dbs []struct{ Name string }
			if code := c.do("GET", "/api/databases", "", &dbs); code != 200 {
				t.Fatalf("databases %d", code)
			}
			got := map[string]bool{}
			for _, d := range dbs {
				got[d.Name] = true
			}
			if !got["shop"] || !got["edge_cases"] || got["template0"] {
				t.Errorf("alice's databases %+v", dbs)
			}

			bob := pgLogin(t, o, name, "bob")
			dbs = nil
			bob.do("GET", "/api/databases", "", &dbs)
			got = map[string]bool{}
			for _, d := range dbs {
				got[d.Name] = true
			}
			if !got["shop"] || got["edge_cases"] {
				t.Errorf("bob's databases %+v", dbs)
			}

			if code, _ := tryLogin(New(*o), fmt.Sprintf(`{"server":%q,"user":"alice","password":"wrong"}`, name)); code != 401 {
				t.Errorf("wrong password %d", code)
			}
		})
	}
}

func TestIntegrationPostgresTables(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			var tables []struct {
				Schema, Name string
				View         bool
				DataSize     int64
			}
			if code := c.do("GET", "/api/databases/shop/tables", "", &tables); code != 200 {
				t.Fatalf("tables %d", code)
			}
			got := map[string]bool{}
			views := map[string]bool{}
			for _, tb := range tables {
				got[tb.Schema+"."+tb.Name] = true
				views[tb.Schema+"."+tb.Name] = tb.View
			}
			for _, want := range []string{"public.customers", "public.orders", "public.order_items", "reports.daily_sales", "public.order_totals"} {
				if !got[want] {
					t.Errorf("missing %s in %+v", want, tables)
				}
			}
			if !views["public.order_totals"] || views["public.customers"] {
				t.Errorf("views %+v", views)
			}
			if got["pg_catalog.pg_class"] || got["information_schema.tables"] {
				t.Error("system tables listed")
			}

			bob := pgLogin(t, o, name, "bob")
			if code := bob.do("GET", "/api/databases/edge_cases/tables", "", nil); code == 200 {
				t.Error("bob listed edge_cases")
			}
		})
	}
}
