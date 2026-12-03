// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationPartitions(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			db := "alice_parts_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil); code != 201 {
				t.Fatalf("create db %d", code)
			}
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CREATE TABLE t (id int primary key, v int); INSERT INTO t VALUES (1,1),(2,2),(3,3),(4,4),(5,5)"}`, db), nil)
			base := "/api/databases/" + db + "/tables/t"

			type info struct {
				Method, Expression string
				Partitions         []struct {
					Name        string
					Rows        int64
					Description string
				}
			}
			var p info
			if code := c.do("GET", base+"/partitions", "", &p); code != 200 || p.Method != "" || len(p.Partitions) != 0 {
				t.Fatalf("plain table %d %+v", code, p)
			}
			var res struct {
				SQL     string
				Results []struct{ Table, Op, Type, Message string }
			}
			if code := c.do("POST", base+"/partition", `{"method":"HASH","columns":["id"],"count":3,"preview":true}`, &res); code != 200 || res.SQL != "ALTER TABLE `"+db+"`.`t` PARTITION BY HASH (`id`) PARTITIONS 3" {
				t.Fatalf("preview %d %+v", code, res)
			}
			if code := c.do("POST", base+"/partition", `{"method":"HASH","columns":["id"],"count":3}`, &res); code != 200 {
				t.Fatalf("partition %d %+v", code, res)
			}
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"ANALYZE TABLE t"}`, db), nil)
			if code := c.do("GET", base+"/partitions", "", &p); code != 200 || p.Method != "HASH" || !strings.Contains(p.Expression, "id") || len(p.Partitions) != 3 || p.Partitions[0].Name != "p0" {
				t.Fatalf("partitioned %d %+v", code, p)
			}
			if code := c.do("POST", base+"/partitions/check", `{"names":["p0","p1"]}`, &res); code != 200 || len(res.Results) == 0 || !strings.Contains(res.SQL, "CHECK PARTITION `p0`, `p1`") {
				t.Fatalf("check %d %+v", code, res)
			}
			if code := c.do("POST", base+"/partitions/truncate", `{"names":["p1"]}`, &res); code != 200 || res.SQL != "ALTER TABLE `"+db+"`.`t` TRUNCATE PARTITION `p1`" {
				t.Fatalf("truncate %d %+v", code, res)
			}
			if code := c.do("POST", base+"/partitions/coalesce", `{"names":["p1"]}`, &res); code != 400 {
				t.Fatalf("unknown op %d", code)
			}
			if code := c.do("POST", base+"/unpartition", `{}`, &res); code != 200 || !strings.HasSuffix(res.SQL, "REMOVE PARTITIONING") {
				t.Fatalf("unpartition %d %+v", code, res)
			}
			if c.do("GET", base+"/partitions", "", &p); p.Method != "" {
				t.Fatalf("still partitioned %+v", p)
			}
		})
	}
}
