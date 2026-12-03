// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationViews(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			db := "alice_view_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil); code != 201 {
				t.Fatalf("create db %d", code)
			}
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			api := "/api/databases/" + db
			var res struct{ SQL, Error, Message string }
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CREATE TABLE t (id int primary key, n int); INSERT INTO t VALUES (1, 5), (2, 50)"}`, db), nil)

			var hits []struct {
				Table string
				Count int64
			}
			if code := c.do("POST", api+"/search", `{"term":"50"}`, &hits); code != 200 || len(hits) != 1 || hits[0].Table != "t" || hits[0].Count != 1 {
				t.Fatalf("search %d %+v", code, hits)
			}
			var page struct {
				Rows  [][]any
				Total int64
			}
			if code := c.do("POST", api+"/tables/t/rows/query", `{"search":"5"}`, &page); code != 200 || len(page.Rows) != 2 {
				t.Fatalf("rows search %d %+v", code, page)
			}
			if c.do("POST", api+"/tables/t/rows/query", `{"search":"50","filters":[{"column":"id","op":"eq","value":"1"}]}`, &page); len(page.Rows) != 0 {
				t.Fatalf("search with filter %+v", page)
			}

			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CREATE TABLE s (id int primary key, v varchar(20)); INSERT INTO s VALUES (1, 'a-b'), (2, 'A-B-c'), (3, 'x')"}`, db), nil)
			var rep struct {
				SQL  string
				Rows int64
			}
			if code := c.do("POST", api+"/tables/s/replace", `{"column":"v","find":"-","replace":"_","preview":true}`, &rep); code != 200 || rep.Rows != 2 || !strings.Contains(rep.SQL, "REPLACE(`v`, '-', '_')") {
				t.Fatalf("replace preview %d %+v", code, rep)
			}
			if code := c.do("POST", api+"/tables/s/replace", `{"column":"v","find":"-","replace":"_"}`, &rep); code != 200 || rep.Rows != 2 {
				t.Fatalf("replace %d %+v", code, rep)
			}
			var vals queryResult
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"SELECT GROUP_CONCAT(v ORDER BY id) FROM s"}`, db), &vals)
			if fmt.Sprint(vals.Results[0].Rows) != "[[a_b,A_B_c,x]]" {
				t.Fatalf("after replace %+v", vals)
			}
			if code := c.do("POST", api+"/tables/s/replace", `{"column":"id","find":"1","replace":"2"}`, &rep); code != 400 {
				t.Fatalf("replace in a number column %d", code)
			}

			body := `{"name":"big","definition":"SELECT id, n FROM t WHERE n > 10;","checkOption":"cascaded","preview":true}`
			if code := c.do("POST", api+"/views", body, &res); code != 200 || !strings.HasPrefix(res.SQL, "CREATE VIEW") {
				t.Fatalf("preview %d %+v", code, res)
			}
			if code := c.do("POST", api+"/views", strings.Replace(body, `,"preview":true`, "", 1), &res); code != 201 {
				t.Fatalf("create %d %+v", code, res)
			}
			var v struct{ Definition, Algorithm, Security, CheckOption string }
			if code := c.do("GET", api+"/tables/big/view", "", &v); code != 200 || v.CheckOption != "CASCADED" || v.Security != "DEFINER" || !strings.Contains(v.Definition, "10") {
				t.Fatalf("read %d %+v", code, v)
			}
			if code := c.do("POST", api+"/tables/big/view", `{"definition":"SELECT id FROM t","security":"INVOKER"}`, &res); code != 200 || !strings.HasPrefix(res.SQL, "CREATE OR REPLACE SQL SECURITY INVOKER VIEW") {
				t.Fatalf("replace %d %+v", code, res)
			}
			c.do("GET", api+"/tables/big/view", "", &v)
			if v.Security != "INVOKER" || v.CheckOption != "" || strings.Contains(v.Definition, "10") {
				t.Fatalf("after replace %+v", v)
			}
			if code := c.do("GET", api+"/tables/t/view", "", &res); code != 409 || res.Error != "ddl.not_view" {
				t.Fatalf("table as view %d %+v", code, res)
			}
			if code := c.do("POST", api+"/views", `{"name":"bad","definition":"SELECT nope FROM t"}`, &res); code != 422 || !strings.Contains(res.Message, "nope") {
				t.Fatalf("bad select %d %+v", code, res)
			}
		})
	}
}
