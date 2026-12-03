// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationCopyDatabase(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			sfx := strings.NewReplacer(".", "_", ":", "_").Replace(name)
			src, cp, mv := "alice_cpsrc_"+sfx, "alice_cpdst_"+sfx, "alice_cpmv_"+sfx
			for _, db := range []string{src, cp, mv} {
				c.do("DELETE", "/api/databases/"+db, "", nil)
				defer c.do("DELETE", "/api/databases/"+db, "", nil)
			}
			c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q,"collation":"utf8mb4_bin"}`, src), nil)
			api := "/api/databases/" + src
			var out queryResult
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CREATE TABLE p (id int primary key, n varchar(10)); CREATE TABLE ch (id int primary key, p_id int, FOREIGN KEY (p_id) REFERENCES p (id)); INSERT INTO p VALUES (1, 'a'), (2, 'b'); INSERT INTO ch VALUES (1, 2); CREATE VIEW v AS SELECT COUNT(*) AS n FROM p"}`, src), &out)
			c.do("POST", api+"/triggers", `{"name":"p_bi","timing":"BEFORE","event":"INSERT","table":"p","body":"SET NEW.n = UPPER(NEW.n)"}`, nil)
			c.do("POST", api+"/routines", `{"type":"FUNCTION","name":"two","returns":"int","body":"RETURN 2","deterministic":true}`, nil)
			c.do("POST", api+"/routines", `{"type":"PROCEDURE","name":"pr","body":"BEGIN\n SELECT 1;\n SELECT 2;\nEND"}`, nil)
			c.do("POST", api+"/events", `{"name":"ev","every":"1","unit":"DAY","body":"DELETE FROM ch WHERE id > 100"}`, nil)

			var res struct {
				SQL, Error, Message string
				Statements          int
			}
			if code := c.do("POST", api+"/copy", fmt.Sprintf(`{"name":%q,"data":true,"preview":true}`, cp), &res); code != 200 || !strings.HasPrefix(res.SQL, "CREATE DATABASE `"+cp+"` COLLATE utf8mb4_bin") {
				t.Fatalf("preview %d %+v", code, res)
			}
			if code := c.do("POST", api+"/copy", fmt.Sprintf(`{"name":%q,"data":true}`, cp), &res); code != 201 {
				t.Fatalf("copy %d %+v", code, res)
			}
			check := func(db string) {
				t.Helper()
				c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"SELECT n FROM v; SELECT two(); INSERT INTO p VALUES (3, 'c'); SELECT n FROM p WHERE id = 3; SELECT COUNT(*) FROM ch"}`, db), &out)
				if len(out.Results) != 5 || fmt.Sprint(out.Results[0].Rows) != "[[2]]" || fmt.Sprint(out.Results[1].Rows) != "[[2]]" ||
					fmt.Sprint(out.Results[3].Rows) != "[[C]]" || fmt.Sprint(out.Results[4].Rows) != "[[1]]" {
					t.Fatalf("%s objects %+v", db, out)
				}
				var evs struct{ Events []struct{ Name string } }
				c.do("GET", "/api/databases/"+db+"/events", "", &evs)
				var rts []struct{ Name string }
				c.do("GET", "/api/databases/"+db+"/routines", "", &rts)
				if len(evs.Events) != 1 || len(rts) != 2 {
					t.Fatalf("%s routines %+v events %+v", db, rts, evs)
				}
			}
			check(cp)
			if code := c.do("POST", api+"/copy", fmt.Sprintf(`{"name":%q,"data":true}`, cp), &res); code != 422 {
				t.Fatalf("copy onto an existing database %d %+v", code, res)
			}
			if code := c.do("POST", api+"/copy", fmt.Sprintf(`{"name":%q,"data":true,"rename":true}`, mv), &res); code != 201 {
				t.Fatalf("rename %d %+v", code, res)
			}
			check(mv)
			var tables []struct{ Name string }
			if code := c.do("GET", api+"/tables", "", &tables); code == 200 && len(tables) > 0 {
				t.Fatalf("source still there after rename %+v", tables)
			}
		})
	}
}
