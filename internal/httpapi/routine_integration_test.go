// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationRoutines(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			db := "alice_rt_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil); code != 201 {
				t.Fatalf("create db %d", code)
			}
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			api := "/api/databases/" + db + "/routines"
			var res struct{ SQL, Error, Message string }

			proc := `{"type":"procedure","name":"bump","params":[{"mode":"IN","name":"a","type":"int"},{"mode":"OUT","name":"b","type":"varchar(20)"}],
				"body":"BEGIN\n  SET b = CONCAT(a + 1, '!');\nEND;","comment":"adds one","security":"INVOKER"}`
			if code := c.do("POST", api, proc, &res); code != 201 {
				t.Fatalf("create proc %d %+v", code, res)
			}
			fn := `{"type":"function","name":"twice","params":[{"name":"x","type":"decimal(10,2)"}],"returns":"decimal(12,2)","body":"RETURN x * 2","deterministic":true,"dataAccess":"NO SQL"}`
			if code := c.do("POST", api, fn, &res); code != 201 {
				t.Fatalf("create fn %d %+v", code, res)
			}

			var list []struct{ Name, Type, Returns string }
			if code := c.do("GET", api, "", &list); code != 200 || len(list) != 2 || list[0].Name != "bump" || list[1].Returns != "decimal(12,2)" {
				t.Fatalf("list %d %+v", code, list)
			}

			var p struct {
				Name, Comment, Security string
				Body                    *string
				Params                  []struct{ Mode, Name, Type string }
			}
			if code := c.do("GET", api+"/procedure/bump", "", &p); code != 200 || p.Body == nil || !strings.Contains(*p.Body, "CONCAT") ||
				len(p.Params) != 2 || p.Params[1].Mode != "OUT" || p.Params[1].Type != "varchar(20)" || p.Security != "INVOKER" || p.Comment != "adds one" {
				t.Fatalf("detail %d %+v", code, p)
			}
			var out struct {
				Results []struct{ Rows [][]any }
			}
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CALL bump(41, @r); SELECT @r, twice(2.5)"}`, db), &out)
			if len(out.Results) != 2 || fmt.Sprint(out.Results[1].Rows) != "[[42! 5.00]]" {
				t.Fatalf("call %+v", out)
			}

			// a broken body is refused and the old routine stays
			bad := strings.Replace(proc, "CONCAT(a + 1", "CONCAT(a + 1,,", 1)
			if code := c.do("POST", api+"/procedure/bump", bad, &res); code != 422 {
				t.Fatalf("bad replace %d %+v", code, res)
			}
			if code := c.do("GET", api+"/procedure/bump", "", &p); code != 200 {
				t.Fatalf("old routine lost %d", code)
			}
			renamed := strings.Replace(strings.Replace(proc, `"bump"`, `"bump2"`, 1), "a + 1", "a + 2", 1)
			if code := c.do("POST", api+"/procedure/bump", renamed, &res); code != 200 || !strings.HasPrefix(res.SQL, "CREATE PROCEDURE") {
				t.Fatalf("rename %d %+v", code, res)
			}
			c.do("GET", api, "", &list)
			if len(list) != 2 || list[0].Name != "bump2" {
				t.Fatalf("after rename %+v", list)
			}
			if code := c.do("POST", api+"/function/twice", strings.Replace(fn, `"twice"`, `"bump2"`, 1), &res); code != 200 {
				// a function and a procedure may share a name
				t.Fatalf("function named like the procedure %d %+v", code, res)
			}
			if code := c.do("POST", api+"/procedure/bump2/drop", `{}`, &res); code != 200 || res.SQL != "DROP PROCEDURE `"+db+"`.`bump2`" {
				t.Fatalf("drop %d %+v", code, res)
			}
			if code := c.do("GET", api+"/procedure/bump2", "", &res); code != 404 {
				t.Fatalf("dropped still there %d", code)
			}
		})
	}
}
