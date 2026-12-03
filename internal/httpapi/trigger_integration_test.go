// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationTriggersEvents(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			db := "alice_trg_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil); code != 201 {
				t.Fatalf("create db %d", code)
			}
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			api := "/api/databases/" + db
			var res struct{ SQL, Error, Message string }
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CREATE TABLE t (id int primary key, n int)"}`, db), nil)

			trg := `{"name":"t_bi","timing":"BEFORE","event":"INSERT","table":"t","body":"SET NEW.n = COALESCE(NEW.n, 0) + 1;"}`
			if code := c.do("POST", api+"/triggers", trg, &res); code != 201 {
				t.Fatalf("create trigger %d %+v", code, res)
			}
			var out struct{ Results []struct{ Rows [][]any } }
			run := func(sql string) {
				out.Results = nil
				c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":%q}`, db, sql), &out)
			}
			run("INSERT INTO t (id) VALUES (1); SELECT n FROM t WHERE id = 1")
			if len(out.Results) != 2 || fmt.Sprint(out.Results[1].Rows) != "[[1]]" {
				t.Fatalf("trigger did not run %+v", out)
			}
			if code := c.do("POST", api+"/triggers/t_bi", strings.Replace(trg, "+ 1", "+ ", 1), &res); code != 422 {
				t.Fatalf("bad replace %d %+v", code, res)
			}
			if code := c.do("POST", api+"/triggers/t_bi", strings.Replace(strings.Replace(trg, "+ 1", "+ 10", 1), `"t_bi"`, `"t_bi2"`, 1), &res); code != 200 {
				t.Fatalf("replace %d %+v", code, res)
			}
			var list []struct{ Name, Table, Statement string }
			if c.do("GET", api+"/triggers", "", &list); len(list) != 1 || list[0].Name != "t_bi2" || list[0].Table != "t" || !strings.Contains(list[0].Statement, "+ 10") {
				t.Fatalf("triggers %+v", list)
			}
			run("INSERT INTO t (id) VALUES (2); SELECT n FROM t WHERE id = 2")
			if fmt.Sprint(out.Results[1].Rows) != "[[10]]" {
				t.Fatalf("new trigger %+v", out)
			}
			if code := c.do("POST", api+"/triggers/t_bi2/drop", `{}`, &res); code != 200 {
				t.Fatalf("drop trigger %d %+v", code, res)
			}

			var m struct {
				SQL     string
				Results []struct{ Table, Op, Type, Message string }
			}
			for _, op := range []string{"check", "analyze", "optimize", "repair"} {
				if code := c.do("POST", api+"/maintenance", `{"op":"`+op+`","tables":["t"]}`, &m); code != 200 || len(m.Results) == 0 || m.Results[0].Table != db+".t" {
					t.Fatalf("%s %d %+v", op, code, m)
				}
			}
			if code := c.do("POST", api+"/maintenance", `{"op":"check","tables":["missing"]}`, &m); code != 200 || !strings.EqualFold(m.Results[0].Type, "error") {
				t.Fatalf("missing table %d %+v", code, m)
			}

			ev := `{"name":"cleanup","every":"1","unit":"DAY","starts":"2030-01-01 03:00:00","preserve":true,"comment":"nightly","body":"DELETE FROM t WHERE n > 100;"}`
			if code := c.do("POST", api+"/events", ev, &res); code != 201 {
				t.Fatalf("create event %d %+v", code, res)
			}
			var evs struct {
				Scheduler string
				Events    []struct {
					Name, Every, Unit, Starts, Comment, Body string
					Preserve, Enabled                        bool
				}
			}
			c.do("GET", api+"/events", "", &evs)
			if len(evs.Events) != 1 || evs.Events[0].Every != "1" || evs.Events[0].Unit != "DAY" || !strings.HasPrefix(evs.Events[0].Starts, "2030-01-01 03:00") ||
				!evs.Events[0].Preserve || evs.Events[0].Enabled || !strings.Contains(evs.Events[0].Body, "DELETE") || evs.Scheduler == "" {
				t.Fatalf("events %+v", evs)
			}
			alter := `{"name":"purge","at":"2031-05-06 07:08:09","enabled":true,"preserve":true,"body":"DELETE FROM t"}`
			if code := c.do("POST", api+"/events/cleanup", alter, &res); code != 200 || !strings.Contains(res.SQL, "RENAME TO") {
				t.Fatalf("alter event %d %+v", code, res)
			}
			c.do("GET", api+"/events", "", &evs)
			if len(evs.Events) != 1 || evs.Events[0].Name != "purge" || evs.Events[0].Every != "" || !evs.Events[0].Enabled {
				t.Fatalf("after alter %+v", evs)
			}
			if code := c.do("POST", api+"/events/purge/drop", `{}`, &res); code != 200 {
				t.Fatalf("drop event %d %+v", code, res)
			}
		})
	}
}
