// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"net/url"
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

func TestIntegrationPostgresBrowse(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			var st struct {
				Columns []struct {
					Name, Type, Kind string
				}
				ForeignKeys []struct{ Name, RefTable string }
				Triggers    []struct{ Name, Timing, Event string }
				Key         []string
			}
			if code := c.do("GET", "/api/databases/shop/schemas/public/tables/orders/structure", "", &st); code != 200 {
				t.Fatalf("structure %d", code)
			}
			if len(st.Columns) != 5 || st.Columns[2].Kind != "enum" || st.Columns[2].Type != "order_status" || strings.Join(st.Key, ",") != "id" {
				t.Errorf("columns %+v key %v", st.Columns, st.Key)
			}
			if len(st.ForeignKeys) != 1 || st.ForeignKeys[0].RefTable != "customers" || len(st.Triggers) != 1 || st.Triggers[0].Timing != "AFTER" || st.Triggers[0].Event != "UPDATE" {
				t.Errorf("fks %+v triggers %+v", st.ForeignKeys, st.Triggers)
			}
			st.Key = nil
			if code := c.do("GET", "/api/databases/shop/schemas/reports/tables/daily_sales/structure", "", &st); code != 200 || strings.Join(st.Key, ",") != "day" {
				t.Errorf("reports.daily_sales %d %v", code, st.Key)
			}
			if code := c.do("GET", "/api/databases/shop/schemas/public/tables/nope/structure", "", nil); code != 404 {
				t.Errorf("missing table %d", code)
			}

			var p struct {
				Rows  [][]any
				Keys  [][]any
				Total int64
				SQL   string
			}
			if code := c.do("POST", "/api/databases/shop/schemas/public/tables/customers/rows/query", `{"limit":50,"sort":{"column":"name"}}`, &p); code != 200 {
				t.Fatalf("rows %d", code)
			}
			if len(p.Rows) != 5 || p.Rows[0][2] != "Ana Petrović" || p.Total != 5 || len(p.Keys) != 5 || !strings.Contains(p.SQL, `"public"."customers"`) {
				t.Fatalf("rows %+v", p)
			}
			if code := c.do("POST", "/api/databases/shop/schemas/public/tables/customers/rows/query", `{"filters":[{"column":"city","op":"contains","value":"Novi"}]}`, &p); code != 200 || len(p.Rows) != 1 || p.Total != 1 {
				t.Errorf("filter %d %+v", code, p)
			}
			if code := c.do("POST", "/api/databases/edge_cases/schemas/public/tables/types/rows/query", `{"sort":{"column":"id"}}`, &p); code != 200 {
				t.Fatalf("types %d", code)
			}
			raw, _ := p.Rows[0][5].(map[string]any)
			if raw == nil || !strings.EqualFold(fmt.Sprint(raw["hex"]), "00ff10ab") || !strings.Contains(fmt.Sprint(p.Rows[0][1]), "raven") {
				t.Errorf("types row %+v", p.Rows[0])
			}
		})
	}
}

// pgExec runs statements directly as alice, for setting up and cleaning up; database "" is alice's default.
func pgExec(t *testing.T, o *Options, name, database string, stmts ...string) {
	t.Helper()
	var target dbx.Target
	for _, s := range o.Servers {
		if s.Name == name {
			target = dbx.Target{Host: s.Host, Port: s.Port, Engine: config.EnginePostgres, Database: database}
		}
	}
	db, err := o.Opener.Open(context.Background(), target, "alice", itPassword())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func TestIntegrationPostgresRows(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_rows WITH (FORCE)", "CREATE DATABASE alice_pg_rows")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_rows WITH (FORCE)")
			pgExec(t, o, name, "alice_pg_rows", "CREATE TABLE notes (id integer GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, title text NOT NULL, body text, raw bytea, doc jsonb)")
			c := pgLogin(t, o, name, "alice")
			base := "/api/databases/alice_pg_rows/schemas/public/tables/notes"
			var res struct {
				SQL      string
				Affected int64
			}
			if code := c.do("POST", base+"/rows", `{"values":{"title":"it's first","raw":"0x00ff","doc":"{\"a\": 1}"}}`, &res); code != 201 || res.Affected != 1 || !strings.Contains(res.SQL, `INSERT INTO "public"."notes"`) || !strings.Contains(res.SQL, `'it''s first'`) {
				t.Fatalf("insert %d %+v", code, res)
			}
			var p struct {
				Rows [][]any
				Keys [][]any
			}
			c.do("POST", base+"/rows/query", `{}`, &p)
			if len(p.Rows) != 1 || p.Rows[0][1] != "it's first" || len(p.Keys) != 1 {
				t.Fatalf("after insert %+v", p)
			}
			key := fmt.Sprint(p.Keys[0][0])
			if code := c.do("POST", base+"/rows/update", `{"key":["`+key+`"],"values":{"body":"line one"}}`, &res); code != 200 || res.Affected != 1 || strings.Contains(res.SQL, "LIMIT") {
				t.Fatalf("update %d %+v", code, res)
			}
			if code := c.do("POST", base+"/replace", `{"column":"title","find":"first","replace":"second"}`, &res); code != 200 || res.Affected != 1 {
				t.Fatalf("replace %d %+v", code, res)
			}
			if code := c.do("POST", base+"/replace", `{"column":"doc","find":"1","replace":"2"}`, nil); code != 400 {
				t.Errorf("replace in jsonb %d", code)
			}
			c.do("POST", base+"/rows/query", `{}`, &p)
			if p.Rows[0][1] != "it's second" || p.Rows[0][2] != "line one" {
				t.Fatalf("after update %+v", p.Rows)
			}
			if code := c.do("POST", base+"/rows/delete", `{"keys":[["`+key+`"]]}`, &res); code != 200 || res.Affected != 1 {
				t.Fatalf("delete %d %+v", code, res)
			}
			c.do("POST", base+"/rows/query", `{}`, &p)
			if len(p.Rows) != 0 {
				t.Errorf("after delete %+v", p.Rows)
			}
		})
	}
}

func TestIntegrationPostgresDownload(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			r := httptest.NewRequest("GET", `/api/databases/edge_cases/schemas/public/tables/types/rows/value?key=`+url.QueryEscape(`["1"]`)+`&column=raw`, nil)
			r.AddCookie(c.cookie)
			rec := serve(c.h, r)
			if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), []byte{0x00, 0xff, 0x10, 0xab}) {
				t.Errorf("download %d %x", rec.Code, rec.Body.Bytes())
			}
		})
	}
}
