// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
	"github.com/stefanpejcic/gavran/internal/pg"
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
			var info struct {
				Server struct {
					Version, User, Charset string
					Uptime                 int64
				}
			}
			if code := c.do("GET", "/api/server/info", "", &info); code != 200 || info.Server.User != "alice" || info.Server.Charset != "UTF8" || info.Server.Uptime <= 0 {
				t.Errorf("server info %d %+v", code, info)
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

			var fk struct {
				Display string
				Values  []struct{ Value, Label string }
			}
			if code := c.do("GET", "/api/databases/shop/schemas/public/tables/orders/fk-values?column=customer_id&q=marko", "", &fk); code != 200 || len(fk.Values) != 1 || fk.Values[0].Value != "2" || fk.Display != "email" {
				t.Errorf("fk values %d %+v", code, fk)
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

func TestIntegrationPostgresQuery(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_query WITH (FORCE)", "CREATE DATABASE alice_pg_query")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_query WITH (FORCE)")
			c := pgLogin(t, o, name, "alice")
			run := func(db, sql string, confirmed bool) (int, queryResult) {
				b, _ := json.Marshal(map[string]any{"sql": sql, "database": db, "confirmed": confirmed})
				var r queryResult
				code := c.do("POST", "/api/query", string(b), &r)
				return code, r
			}
			code, r := run("shop", "SELECT name FROM customers ORDER BY id LIMIT 2;\nSELECT * FROM reports.daily_sales ORDER BY day", false)
			if code != 200 || len(r.Results) != 2 || len(r.Results[0].Rows) != 2 || r.Results[0].Rows[0][0] != "Ana Petrović" || len(r.Results[1].Rows) != 3 || r.Results[1].Line != 2 {
				t.Fatalf("selects %d %+v", code, r)
			}
			var cols map[string][]string
			if code := c.do("GET", "/api/databases/shop/columns", "", &cols); code != 200 || len(cols["customers"]) != 5 || len(cols["reports.daily_sales"]) != 3 {
				t.Errorf("columns %d %v", code, cols)
			}
			code, r = run("alice_pg_query", `CREATE TABLE notes (id integer GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, title text);
CREATE FUNCTION shout(t text) RETURNS text LANGUAGE plpgsql AS $$
BEGIN
  RETURN upper(t) || '!';
END $$;
INSERT INTO notes (title) VALUES ('one'), ('two') RETURNING id;
UPDATE notes SET title = shout(title) WHERE id = 1;
SELECT title FROM notes ORDER BY id`, false)
			if code != 200 || len(r.Results) != 5 || r.Results[0].Error != nil {
				t.Fatalf("script %d %+v", code, r)
			}
			if len(r.Results[2].Rows) != 2 || r.Results[3].Affected == nil || *r.Results[3].Affected != 1 || r.Results[4].Rows[0][0] != "ONE!" {
				t.Errorf("results %+v", r.Results)
			}
			code, r = run("alice_pg_query", "SELECT * FROM nope", false)
			if code != 200 || len(r.Results) != 1 || r.Results[0].Error == nil || r.Results[0].Error.SQLState != "42P01" {
				t.Errorf("error %d %+v", code, r)
			}
			if code, _ := run("alice_pg_query", "DROP TABLE notes", false); code != 409 {
				t.Errorf("drop without confirm %d", code)
			}

			done := make(chan queryResult, 1)
			go func() {
				var r queryResult
				b, _ := json.Marshal(map[string]any{"sql": "SELECT pg_sleep(20)", "id": "pg1", "database": "alice_pg_query"})
				c.do("POST", "/api/query", string(b), &r)
				done <- r
			}()
			time.Sleep(700 * time.Millisecond)
			start := time.Now()
			if code := c.do("POST", "/api/query/cancel", `{"id":"pg1"}`, nil); code != 204 {
				t.Errorf("cancel %d", code)
			}
			select {
			case r := <-done:
				if len(r.Results) != 1 || r.Results[0].Error == nil || r.Results[0].Error.SQLState != "57014" || time.Since(start) > 5*time.Second {
					t.Errorf("cancelled %+v after %s", r, time.Since(start))
				}
			case <-time.After(10 * time.Second):
				t.Fatal("query not cancelled")
			}
		})
	}
}

func TestIntegrationPostgresExport(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			get := func(path string) (int, string) {
				r := httptest.NewRequest("GET", path, nil)
				r.AddCookie(c.cookie)
				rec := serve(c.h, r)
				return rec.Code, rec.Body.String()
			}
			code, body := get("/api/databases/shop/export?format=csv&tables=" + url.QueryEscape(`["customers"]`))
			lines := strings.Split(strings.TrimSpace(body), "\n")
			if code != 200 || len(lines) != 6 || lines[0] != "id,email,name,city,created_at" || !strings.Contains(body, "Ana Petrović") {
				t.Errorf("csv %d %q", code, body)
			}
			code, body = get("/api/databases/shop/export?format=json&schema=reports&tables=" + url.QueryEscape(`["daily_sales"]`))
			if code != 200 || !strings.Contains(body, `"total":105.88`) {
				t.Errorf("json from reports %d %q", code, body)
			}
			code, body = get("/api/databases/edge_cases/export?format=csv&tables=" + url.QueryEscape(`["types"]`))
			if code != 200 || !strings.Contains(body, "0x00ff10ab") {
				t.Errorf("bytea in csv %d %q", code, body)
			}
			rr := httptest.NewRequest("POST", "/api/databases/shop/schemas/public/tables/customers/rows/export", strings.NewReader(`{"keys":[["1"],["3"]],"format":"csv"}`))
			rr.Header.Set("Content-Type", "application/json")
			rr.AddCookie(c.cookie)
			rr.Header.Set(CSRFHeader, c.csrf)
			rec := serve(c.h, rr)
			if l := strings.Split(strings.TrimSpace(rec.Body.String()), "\n"); rec.Code != 200 || len(l) != 3 || !strings.HasPrefix(l[2], "3,") {
				t.Errorf("selection %d %q", rec.Code, rec.Body.String())
			}
			rr = httptest.NewRequest("POST", "/api/databases/shop/schemas/public/tables/customers/rows/export", strings.NewReader(`{"keys":[["1"],["3"]],"format":"sql"}`))
			rr.Header.Set("Content-Type", "application/json")
			rr.AddCookie(c.cookie)
			rr.Header.Set(CSRFHeader, c.csrf)
			rec = serve(c.h, rr)
			if body := rec.Body.String(); rec.Code != 200 || !strings.HasPrefix(body, `INSERT INTO "public"."customers" ("id", "email", "name", "city", "created_at") VALUES`) || strings.Count(body, "\n('") != 2 {
				t.Errorf("selection as sql %d %q", rec.Code, body)
			}
		})
	}
}

func TestIntegrationPostgresImport(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_import WITH (FORCE)", "CREATE DATABASE alice_pg_import")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_import WITH (FORCE)")
			pgExec(t, o, name, "alice_pg_import", "CREATE SCHEMA crm", "CREATE TABLE crm.people (id integer PRIMARY KEY, name text NOT NULL, tags text[], seen timestamptz)")
			c := pgLogin(t, o, name, "alice")
			csv := "id,name,tags,seen\n1,Ana,\"{a,b}\",2025-01-01 10:00:00+00\n2,Marko,\\N,\\N\n"
			if res := c.importFile("/api/databases/alice_pg_import/import?format=csv&schema=crm&table=people", []byte(csv)); res.Done == nil || res.Done.Statements != 2 {
				t.Fatalf("csv import %+v", res.Error)
			}
			js := `[{"id": 3, "name": "Jelena", "tags": "{x}"}]`
			if res := c.importFile("/api/databases/alice_pg_import/import?format=json&schema=crm&table=people", []byte(js)); res.Done == nil || res.Done.Statements != 1 {
				t.Fatalf("json import %+v", res.Error)
			}
			var p struct{ Rows [][]any }
			c.do("POST", "/api/databases/alice_pg_import/schemas/crm/tables/people/rows/query", `{"sort":{"column":"id"}}`, &p)
			if len(p.Rows) != 3 || p.Rows[0][2] != "{a,b}" || p.Rows[1][2] != nil || p.Rows[2][1] != "Jelena" {
				t.Errorf("rows %+v", p.Rows)
			}
			// a bad row names its line
			if res := c.importFile("/api/databases/alice_pg_import/import?format=csv&schema=crm&table=people", []byte("id,name\n1,Again\n")); res.Error == nil || res.Error.Line != 2 {
				t.Errorf("duplicate key %+v", res)
			}
		})
	}
}

func TestIntegrationPostgresDDL(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_ddl WITH (FORCE)")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_ddl WITH (FORCE)")
			c := pgLogin(t, o, name, "alice")
			var res struct{ SQL, Error, Message string }
			if code := c.do("POST", "/api/databases", `{"name":"alice_pg_ddl"}`, &res); code != 201 || res.SQL != `CREATE DATABASE "alice_pg_ddl"` {
				t.Fatalf("create database %d %+v", code, res)
			}
			pgExec(t, o, name, "alice_pg_ddl", "CREATE SCHEMA crm", "CREATE SCHEMA empty", "CREATE TABLE crm.cities (name text PRIMARY KEY)", "INSERT INTO crm.cities VALUES ('Niš')")
			var schemas []string
			if c.do("GET", "/api/databases/alice_pg_ddl/schemas", "", &schemas); strings.Join(schemas, ",") != "crm,empty,public" {
				t.Errorf("schemas %v", schemas)
			}

			db := "/api/databases/alice_pg_ddl/schemas/crm/tables"
			create := `{"name":"people","columns":[
				{"name":"id","type":"integer","autoIncrement":true},
				{"name":"name","type":"text","default":{"kind":"value","value":"nobody"},"comment":"Full name"},
				{"name":"city","type":"text","nullable":true}],
				"indexes":[{"kind":"primary","columns":[{"column":"id"}]},{"name":"people_name","kind":"index","columns":[{"column":"name"}]}],
				"foreignKeys":[{"name":"people_city","columns":["city"],"refTable":"cities","refColumns":["name"],"onDelete":"set null"}],
				"options":{"comment":"People"}}`
			if code := c.do("POST", db, create, &res); code != 201 || !strings.Contains(res.SQL, `CREATE TABLE "crm"."people"`) {
				t.Fatalf("create table %d %+v", code, res)
			}
			pgExec(t, o, name, "alice_pg_ddl", "INSERT INTO crm.people (name, city) VALUES ('Ana', 'Niš'), (DEFAULT, NULL)")

			var st struct {
				Definitions []struct {
					Name, Type, Comment string
					AutoIncrement       bool
					Default             *struct{ Kind, Value string }
				}
				Indexes []struct{ Name string }
				Options struct{ Comment string }
				Kind    string
			}
			if code := c.do("GET", db+"/people/structure", "", &st); code != 200 || len(st.Definitions) != 3 || !st.Definitions[0].AutoIncrement ||
				st.Definitions[1].Default == nil || st.Definitions[1].Default.Value != "nobody" || st.Definitions[1].Comment != "Full name" || st.Options.Comment != "People" || st.Kind != "r" {
				t.Fatalf("structure %d %+v", code, st)
			}

			alter := `{"ops":[
				{"op":"change_column","name":"name","column":{"name":"full_name","type":"varchar(100)","nullable":true}},
				{"op":"add_column","column":{"name":"age","type":"smallint","nullable":true,"default":{"kind":"value","value":"0"}}},
				{"op":"add_index","index":{"name":"people_age","kind":"unique","columns":[{"column":"age"},{"column":"full_name"}]}},
				{"op":"drop_index","name":"people_name"},
				{"op":"drop_foreign_key","name":"people_city"},
				{"op":"options","options":{"comment":"Everyone"}}]}`
			if code := c.do("POST", db+"/people/alter", alter, &res); code != 200 || !strings.Contains(res.SQL, `RENAME COLUMN "name" TO "full_name"`) {
				t.Fatalf("alter %d %+v", code, res)
			}
			c.do("GET", db+"/people/structure", "", &st)
			if st.Definitions[1].Name != "full_name" || st.Definitions[1].Type != "character varying(100)" || st.Definitions[1].Comment != "" || len(st.Definitions) != 4 || st.Options.Comment != "Everyone" {
				t.Errorf("after alter %+v", st)
			}
			// a failing step rolls back the steps before it
			bad := `{"ops":[{"op":"add_column","column":{"name":"x","type":"integer","nullable":true}},{"op":"drop_column","name":"nope"}]}`
			if code := c.do("POST", db+"/people/alter", bad, &res); code != 422 {
				t.Errorf("bad alter %d %+v", code, res)
			}
			c.do("GET", db+"/people/structure", "", &st)
			if len(st.Definitions) != 4 {
				t.Errorf("the failed alter left a column: %+v", st.Definitions)
			}
			if code := c.do("POST", db+"/people/alter", `{"ops":[{"op":"options","options":{"engine":"InnoDB"}}]}`, &res); code != 400 || res.Error != "ddl.invalid" {
				t.Errorf("engine %d %+v", code, res)
			}

			if code := c.do("POST", db+"/people/copy", `{"name":"people2","data":true}`, &res); code != 201 {
				t.Fatalf("copy %d %+v", code, res)
			}
			var p struct{ Rows [][]any }
			c.do("POST", db+"/people2/rows/query", `{}`, &p)
			if len(p.Rows) != 2 {
				t.Errorf("copied rows %+v", p.Rows)
			}
			if code := c.do("POST", db+"/people2/rename", `{"name":"moved","schema":"public"}`, &res); code != 200 {
				t.Fatalf("rename %d %+v", code, res)
			}
			if code := c.do("POST", "/api/databases/alice_pg_ddl/schemas/public/tables/moved/truncate", `{}`, &res); code != 200 {
				t.Fatalf("truncate %d %+v", code, res)
			}
			c.do("POST", "/api/databases/alice_pg_ddl/schemas/public/tables/moved/rows/query", `{}`, &p)
			if len(p.Rows) != 0 {
				t.Errorf("after truncate %+v", p.Rows)
			}
			if code := c.do("POST", db+"/people/rename", `{"name":"x","database":"shop"}`, &res); code != 400 {
				t.Errorf("move to another database %d", code)
			}
			pgExec(t, o, name, "alice_pg_ddl", "CREATE VIEW crm.v AS SELECT 1 AS one")
			if code := c.do("POST", db+"/v/drop", `{}`, &res); code != 200 || res.SQL != `DROP VIEW "crm"."v"` {
				t.Errorf("drop view %d %+v", code, res)
			}
			if code := c.do("POST", "/api/databases/alice_pg_ddl/schemas/public/tables/moved/drop", `{}`, &res); code != 200 {
				t.Errorf("drop %d %+v", code, res)
			}
			var tables []struct{ Name string }
			c.do("GET", "/api/databases/alice_pg_ddl/tables", "", &tables)
			if len(tables) != 2 {
				t.Errorf("tables left %+v", tables)
			}
			// dropping the database closes this session's own connections to it first
			if code := c.do("DELETE", "/api/databases/alice_pg_ddl", "", &res); code != 200 {
				t.Fatalf("drop database %d %+v", code, res)
			}
		})
	}
}

// pgRows runs one query directly as alice and returns its rows as text.
func pgRows(t *testing.T, o *Options, name, database, q string) [][]string {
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
	rows, err := db.Query(q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out [][]string
	for rows.Next() {
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			row[i] = v.String
		}
		out = append(out, row)
	}
	return out
}

// pgFingerprint is every table's rows, columns, constraints, indexes, triggers and views, and the enums, to compare a copy with its source.
func pgFingerprint(t *testing.T, o *Options, name, database string) map[string]string {
	t.Helper()
	out := map[string]string{}
	tables := pgRows(t, o, name, database, `SELECT quote_ident(n.nspname) || '.' || quote_ident(c.relname) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'v', 'm') AND n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema' ORDER BY 1`)
	for _, tb := range tables {
		rows := pgRows(t, o, name, database, "SELECT count(*), md5(COALESCE(string_agg(x::text, '|' ORDER BY x::text), '')) FROM "+tb[0]+" x")
		out[tb[0]+" rows"] = strings.Join(rows[0], " ")
		cols := pgRows(t, o, name, database, `SELECT string_agg(a.attname || ' ' || format_type(a.atttypid, a.atttypmod) || ' ' || a.attnotnull || ' ' || a.attidentity::text || a.attgenerated::text
			|| ' ' || COALESCE(pg_get_expr(d.adbin, d.adrelid), ''), ', ' ORDER BY a.attnum)
			FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
			WHERE a.attrelid = '`+tb[0]+`'::regclass AND a.attnum > 0 AND NOT a.attisdropped`)
		out[tb[0]+" columns"] = cols[0][0]
		cons := pgRows(t, o, name, database, `SELECT COALESCE(string_agg(conname || ' ' || pg_get_constraintdef(oid), ', ' ORDER BY conname), '') FROM pg_constraint WHERE conrelid = '`+tb[0]+`'::regclass`)
		out[tb[0]+" constraints"] = cons[0][0]
		idx := pgRows(t, o, name, database, `SELECT COALESCE(string_agg(pg_get_indexdef(indexrelid), ', ' ORDER BY pg_get_indexdef(indexrelid)), '') FROM pg_index WHERE indrelid = '`+tb[0]+`'::regclass`)
		out[tb[0]+" indexes"] = idx[0][0]
		trg := pgRows(t, o, name, database, `SELECT COALESCE(string_agg(pg_get_triggerdef(oid), ', ' ORDER BY tgname), '') FROM pg_trigger WHERE tgrelid = '`+tb[0]+`'::regclass AND NOT tgisinternal`)
		out[tb[0]+" triggers"] = trg[0][0]
	}
	enums := pgRows(t, o, name, database, `SELECT COALESCE(string_agg(t.typname || ':' || e.enumlabel, ',' ORDER BY t.typname, e.enumsortorder), '') FROM pg_type t JOIN pg_enum e ON e.enumtypid = t.oid`)
	out["enums"] = enums[0][0]
	return out
}

func TestIntegrationPostgresDumpRoundTrip(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			for _, src := range []string{"shop", "edge_cases"} {
				dst := "alice_pg_rt_" + src
				pgExec(t, o, name, "", "DROP DATABASE IF EXISTS "+dst+" WITH (FORCE)", "CREATE DATABASE "+dst)
				defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS "+dst+" WITH (FORCE)")
				r := httptest.NewRequest("GET", "/api/databases/"+src+"/export?format=sql&gzip=1", nil)
				r.AddCookie(c.cookie)
				rec := serve(c.h, r)
				if rec.Code != 200 {
					t.Fatalf("export %s: %d %s", src, rec.Code, rec.Body)
				}
				res := c.importFile("/api/databases/"+dst+"/import?format=sql", rec.Body.Bytes())
				if res.Done == nil {
					t.Fatalf("import %s: %+v", src, res.Error)
				}
				want, got := pgFingerprint(t, o, name, src), pgFingerprint(t, o, name, dst)
				for k, v := range want {
					if got[k] != v {
						t.Errorf("%s %s:\n got %q\nwant %q", src, k, got[k], v)
					}
				}
				if len(got) != len(want) {
					t.Errorf("%s: %d parts, want %d", src, len(got), len(want))
				}
			}
			// a second import over the first, with the dump's drops, restores again
			r := httptest.NewRequest("GET", "/api/databases/shop/export?format=sql&schema=reports&tables="+url.QueryEscape(`["daily_sales"]`), nil)
			r.AddCookie(c.cookie)
			rec := serve(c.h, r)
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), `CREATE SCHEMA IF NOT EXISTS "reports"`) || strings.Contains(rec.Body.String(), `"customers"`) {
				t.Fatalf("one table %d %s", rec.Code, rec.Body)
			}
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_rt_one WITH (FORCE)", "CREATE DATABASE alice_pg_rt_one")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_rt_one WITH (FORCE)")
			for range 2 {
				if res := c.importFile("/api/databases/alice_pg_rt_one/import?format=sql", rec.Body.Bytes()); res.Done == nil {
					t.Fatalf("import one table: %+v", res.Error)
				}
			}
			if rows := pgRows(t, o, name, "alice_pg_rt_one", "SELECT count(*) FROM reports.daily_sales"); rows[0][0] != "3" {
				t.Errorf("daily_sales rows %v", rows)
			}
			// pg_dump's COPY data is refused with a clear message
			res := c.importFile("/api/databases/alice_pg_rt_one/import?format=sql", []byte("SELECT 1;\nCOPY public.t (id) FROM stdin;\n1\n\\.\n"))
			if res.Error == nil || res.Error.Statement != 2 || !strings.Contains(res.Error.Message, "--inserts") {
				t.Errorf("copy from stdin %+v", res.Error)
			}
		})
	}
}

func TestIntegrationPostgresSearch(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			var hits []struct {
				Table, Schema string
				Count         int
			}
			// case does not matter, as with MySQL's usual collations
			if code := c.do("POST", "/api/databases/shop/search", `{"term":"PETROVIĆ","tables":["customers"]}`, &hits); code != 200 || len(hits) != 1 || hits[0].Table != "customers" || hits[0].Schema != "public" || hits[0].Count != 1 {
				t.Errorf("search %d %+v", code, hits)
			}
			if c.do("POST", "/api/databases/shop/search", `{"term":"105.88","tables":["reports.daily_sales"]}`, &hits); len(hits) != 1 || hits[0].Schema != "reports" {
				t.Errorf("search in reports %+v", hits)
			}
		})
	}
}

func TestIntegrationPostgresViews(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_views WITH (FORCE)", "CREATE DATABASE alice_pg_views")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_views WITH (FORCE)")
			pgExec(t, o, name, "alice_pg_views", "CREATE SCHEMA crm", "CREATE TABLE crm.people (id int PRIMARY KEY, name text)", "INSERT INTO crm.people VALUES (1, 'Ana'), (2, 'Marko')")
			c := pgLogin(t, o, name, "alice")
			var res struct{ SQL string }
			if code := c.do("POST", "/api/databases/alice_pg_views/views", `{"name":"names","schema":"crm","definition":"SELECT id, name FROM crm.people WHERE id > 0;","checkOption":"cascaded"}`, &res); code != 201 {
				t.Fatalf("create view %d %+v", code, res)
			}
			base := "/api/databases/alice_pg_views/schemas/crm/tables/names"
			var v struct{ Definition, CheckOption, Security string }
			if code := c.do("GET", base+"/view", "", &v); code != 200 || !strings.Contains(v.Definition, "FROM crm.people") || v.CheckOption != "CASCADED" || v.Security != "DEFINER" {
				t.Fatalf("view %d %+v", code, v)
			}
			if code := c.do("POST", base+"/view", `{"definition":"SELECT id, name FROM crm.people WHERE id > 1","security":"INVOKER"}`, &res); code != 200 {
				t.Fatalf("replace view %d %+v", code, res)
			}
			var p struct{ Rows [][]any }
			c.do("POST", base+"/rows/query", `{}`, &p)
			if len(p.Rows) != 1 {
				t.Errorf("rows through the view %+v", p.Rows)
			}
			c.do("GET", base+"/view", "", &v)
			if v.Security != "INVOKER" || v.CheckOption != "" {
				t.Errorf("after replace %+v", v)
			}
		})
	}
}

func TestIntegrationPostgresServerPages(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			c := pgLogin(t, o, name, "alice")
			var l struct {
				SQL     string
				Columns []string
				Rows    [][]*string
			}
			for what, want := range map[string]string{"processes": "Id", "variables": "Variable_name", "status": "Variable_name", "overview": "started", "collations": "Collation", "plugins": "Name", "primary": "pid", "replica": "status"} {
				if code := c.do("GET", "/api/server/show/"+what, "", &l); code != 200 || len(l.Columns) == 0 || l.Columns[0] != want {
					t.Errorf("%s %d %v", what, code, l.Columns)
				}
			}
			if code := c.do("GET", "/api/server/show/engines", "", nil); code != 404 {
				t.Errorf("engines %d", code)
			}
			c.do("GET", "/api/server/show/variables", "", &l)
			found := false
			for _, r := range l.Rows {
				found = found || *r[0] == "max_connections"
			}
			if !found {
				t.Error("no max_connections")
			}

			// another session of alice's, ended from the page
			var target dbx.Target
			for _, s := range o.Servers {
				if s.Name == name {
					target = dbx.Target{Host: s.Host, Port: s.Port, Engine: config.EnginePostgres}
				}
			}
			other, err := o.Opener.Open(context.Background(), target, "alice", itPassword())
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			other.SetMaxOpenConns(1)
			var pid string
			if err := other.QueryRow("SELECT pg_backend_pid()").Scan(&pid); err != nil {
				t.Fatal(err)
			}
			var res struct{ SQL, Error string }
			if code := c.do("POST", "/api/server/processes/"+pid+"/kill", `{"query":true}`, &res); code != 200 || res.SQL != "SELECT pg_cancel_backend("+pid+")" {
				t.Errorf("cancel %d %+v", code, res)
			}
			if code := c.do("POST", "/api/server/processes/"+pid+"/kill", `{}`, &res); code != 200 {
				t.Errorf("terminate %d %+v", code, res)
			}
			if code := c.do("POST", "/api/server/processes/999999/kill", `{}`, &res); code != 404 || res.Error != "server.no_process" {
				t.Errorf("no such session %d %+v", code, res)
			}
		})
	}
}

// pgExecAs runs statements directly as one of the test roles.
func pgExecAs(t *testing.T, o *Options, name, user, database string, stmts ...string) {
	t.Helper()
	var target dbx.Target
	for _, s := range o.Servers {
		if s.Name == name {
			target = dbx.Target{Host: s.Host, Port: s.Port, Engine: config.EnginePostgres, Database: database}
		}
	}
	db, err := o.Opener.Open(context.Background(), target, user, itPassword())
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

func TestIntegrationPostgresRoles(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cleanup := func() {
				pgExecAs(t, o, name, "alice", "shop", `DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'dave_pg') THEN
					REVOKE ALL ON DATABASE shop FROM dave_pg; REVOKE ALL ON SCHEMA reports FROM dave_pg; REVOKE ALL ON ALL TABLES IN SCHEMA public, reports FROM dave_pg;
					REVOKE SELECT (name) ON customers FROM dave_pg; END IF; END $$`)
				pgExecAs(t, o, name, "carol", "", "DROP ROLE IF EXISTS dave_pg", "DROP ROLE IF EXISTS readers_pg")
			}
			cleanup()
			defer cleanup()
			carol := pgLogin(t, o, name, "carol")
			var list []struct {
				User   string
				Role   bool
				Global string
			}
			if code := carol.do("GET", "/api/users", "", &list); code != 200 {
				t.Fatalf("users %d", code)
			}
			byName := map[string]string{}
			for _, a := range list {
				byName[a.User] = a.Global
			}
			if _, ok := byName["bob"]; !ok || byName["carol"] != "CREATEDB, CREATEROLE" {
				t.Errorf("roles %+v", list)
			}
			var res struct{ SQL, Error string }
			if code := carol.do("POST", "/api/users/create", `{"user":"dave_pg","password":"it's secret"}`, &res); code != 200 || res.SQL != `CREATE ROLE "dave_pg" WITH LOGIN PASSWORD '********'` {
				t.Fatalf("create %d %+v", code, res)
			}
			if code := carol.do("POST", "/api/users/role", `{"name":"readers_pg"}`, &res); code != 200 {
				t.Fatalf("group role %d %+v", code, res)
			}
			if code := carol.do("POST", "/api/users/grant-role", `{"user":"dave_pg","grantRole":{"user":"readers_pg","role":true}}`, &res); code != 200 {
				t.Fatalf("grant role %d %+v", code, res)
			}
			if code := carol.do("POST", "/api/users/grant", `{"user":"dave_pg","grant":{"privileges":["CREATEDB"]}}`, &res); code != 200 || res.SQL != `ALTER ROLE "dave_pg" WITH CREATEDB` {
				t.Fatalf("attribute %d %+v", code, res)
			}

			// privileges on alice's objects come from alice
			alice := pgLogin(t, o, name, "alice")
			for _, g := range []string{
				`{"user":"dave_pg","grant":{"privileges":["CONNECT"],"database":"shop"}}`,
				`{"user":"dave_pg","grant":{"privileges":["USAGE"],"database":"shop","schema":"reports"}}`,
				`{"user":"dave_pg","grant":{"privileges":["SELECT"],"database":"shop","schema":"reports","table":"daily_sales"}}`,
				`{"user":"dave_pg","grant":{"privileges":["SELECT"],"database":"shop","table":"customers","columns":["name"]}}`,
			} {
				if code := alice.do("POST", "/api/users/grant", g, &res); code != 200 {
					t.Fatalf("grant %s: %d %+v", g, code, res)
				}
			}
			var info struct {
				Grants []struct {
					Text, On  string
					Revocable bool
				}
				Privileges map[string][]string
			}
			if code := alice.do("GET", "/api/users/grants?user=dave_pg", "", &info); code != 200 {
				t.Fatalf("grants %d", code)
			}
			var texts []string
			for _, g := range info.Grants {
				texts = append(texts, g.Text+" @"+g.On)
			}
			want := []string{
				`ALTER ROLE "dave_pg" WITH CREATEDB @`,
				`ALTER ROLE "dave_pg" WITH LOGIN @`,
				`GRANT "readers_pg" TO "dave_pg" @`,
				`GRANT CONNECT ON DATABASE "shop" TO "dave_pg" @shop`,
				`GRANT USAGE ON SCHEMA "reports" TO "dave_pg" @shop`,
				`GRANT SELECT ("name") ON TABLE "public"."customers" TO "dave_pg" @shop`,
				`GRANT SELECT ON TABLE "reports"."daily_sales" TO "dave_pg" @shop`,
			}
			if strings.Join(texts, "\n") != strings.Join(want, "\n") {
				t.Errorf("grants:\n%s\nwant\n%s", strings.Join(texts, "\n"), strings.Join(want, "\n"))
			}
			if len(info.Privileges["schema"]) == 0 {
				t.Error("no schema privileges offered")
			}

			// dave signs in and reads what was granted, nothing more
			dave := &Options{}
			*dave = *o
			dc := func() *client {
				h := New(*dave)
				cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"dave_pg","password":"it's secret"}`, name))
				return &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			}()
			var p struct{ Rows [][]any }
			if code := dc.do("POST", "/api/databases/shop/schemas/reports/tables/daily_sales/rows/query", `{}`, &p); code != 200 || len(p.Rows) != 3 {
				t.Errorf("dave reads daily_sales %d %+v", code, p)
			}
			var qr queryResult
			dc.do("POST", "/api/query", `{"sql":"SELECT * FROM orders","database":"shop"}`, &qr)
			if len(qr.Results) != 1 || qr.Results[0].Error == nil || qr.Results[0].Error.SQLState != "42501" {
				t.Errorf("dave reads orders %+v", qr)
			}
			if code := dc.do("POST", "/api/account/password", `{"password":"new one"}`, &res); code != 200 || res.SQL != `ALTER ROLE CURRENT_USER WITH PASSWORD '********'` {
				t.Errorf("own password %d %+v", code, res)
			}

			// revoking the schema line by its index
			if code := alice.do("POST", "/api/users/revoke", `{"user":"dave_pg","line":4}`, &res); code != 200 || res.SQL != `REVOKE USAGE ON SCHEMA "reports" FROM "dave_pg"` {
				t.Errorf("revoke %d %+v", code, res)
			}
			var holders []struct{ User, Level, Privileges string }
			if code := alice.do("GET", "/api/databases/shop/privileges", "", &holders); code != 200 || len(holders) == 0 {
				t.Errorf("holders %d %+v", code, holders)
			}
			found := false
			for _, h := range holders {
				found = found || h.User == "dave_pg" && h.Privileges == "CONNECT"
			}
			if !found {
				t.Errorf("dave not among the holders of shop: %+v", holders)
			}
			if code := alice.do("GET", "/api/databases/shop/schemas/reports/tables/daily_sales/privileges", "", &holders); code != 200 || len(holders) == 0 {
				t.Errorf("table holders %d %+v", code, holders)
			}
			if code := carol.do("POST", "/api/users/option", `{"user":"dave_pg","option":"lock"}`, &res); code != 200 || res.SQL != `ALTER ROLE "dave_pg" WITH NOLOGIN` {
				t.Errorf("lock %d %+v", code, res)
			}
		})
	}
}

func TestIntegrationPostgresRowShape(t *testing.T) {
	o, names := itPGServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_shape WITH (FORCE)", "CREATE DATABASE alice_pg_shape")
			defer pgExec(t, o, name, "", "DROP DATABASE IF EXISTS alice_pg_shape WITH (FORCE)")
			pgExec(t, o, name, "alice_pg_shape",
				"CREATE TABLE parents (id int PRIMARY KEY)",
				"CREATE TABLE kids (id int PRIMARY KEY, parent int REFERENCES parents (id), note text)",
				"CREATE FUNCTION touch() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RETURN NEW; END$$",
				"CREATE TRIGGER kids_touch BEFORE UPDATE ON kids FOR EACH ROW EXECUTE FUNCTION touch()",
				"CREATE TABLE loose (a int, b text)",
				"CREATE VIEW kid_notes AS SELECT id, note FROM kids")
			var target dbx.Target
			for _, s := range o.Servers {
				if s.Name == name {
					target = dbx.Target{Host: s.Host, Port: s.Port, Engine: config.EnginePostgres, Database: "alice_pg_shape"}
				}
			}
			db, err := o.Opener.Open(context.Background(), target, "alice", itPassword())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			ctx := context.Background()
			for _, table := range []string{"kids", "loose", "kid_notes"} {
				full, err := pg.ReadStructure(ctx, db, "public", table)
				if err != nil {
					t.Fatal(err)
				}
				shape, err := pg.ReadRowShape(ctx, db, "public", table)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(shape.Columns, full.Columns) || !slices.Equal(shape.Key, full.Key) || shape.View != full.View || shape.Kind != full.Kind {
					t.Errorf("%s: row shape %+v differs from the structure %+v", table, shape, full)
				}
				// browsing needs neither, so they are not read
				if shape.ForeignKeys != nil || shape.Triggers != nil {
					t.Errorf("%s: row shape read keys or triggers %+v", table, shape)
				}
			}
			if _, err := pg.ReadRowShape(ctx, db, "public", "missing"); !errors.Is(err, pg.ErrNotFound) {
				t.Errorf("missing table: %v", err)
			}
		})
	}
}
