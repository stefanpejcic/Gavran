// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationDiagram(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			db := "alice_diagram_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil); code != 201 {
				t.Fatalf("create db %d", code)
			}
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			c.do("POST", "/api/query", fmt.Sprintf(`{"database":%q,"sql":"CREATE TABLE a (id int primary key, x int, y int, UNIQUE KEY (x, y)); CREATE TABLE `+"`b<c>`"+` (id int primary key, ax int, ay int, note text, CONSTRAINT fk_b FOREIGN KEY (ax, ay) REFERENCES a (x, y)); CREATE VIEW v AS SELECT id FROM a"}`, db), nil)

			var d struct {
				Tables []struct {
					Name    string
					View    bool
					Columns []struct {
						Name, Type, Key string
						Nullable        bool
					}
				}
				ForeignKeys []struct {
					Table, Name, RefTable string
					Columns, RefColumns   []string
				}
			}
			if code := c.do("GET", "/api/databases/"+db+"/diagram", "", &d); code != 200 {
				t.Fatalf("diagram %d", code)
			}
			if len(d.Tables) != 3 || d.Tables[0].Name != "a" || d.Tables[1].Name != "b<c>" || d.Tables[2].Name != "v" || !d.Tables[2].View || d.Tables[0].View {
				t.Fatalf("tables %+v", d.Tables)
			}
			b := d.Tables[1].Columns
			if len(b) != 4 || b[0].Name != "id" || b[0].Key != "PRI" || !strings.HasPrefix(b[0].Type, "int") || b[0].Nullable || b[3].Name != "note" || !b[3].Nullable {
				t.Fatalf("columns %+v", b)
			}
			if len(d.ForeignKeys) != 1 {
				t.Fatalf("fks %+v", d.ForeignKeys)
			}
			fk := d.ForeignKeys[0]
			if fk.Table != "b<c>" || fk.Name != "fk_b" || fk.RefTable != "a" || strings.Join(fk.Columns, ",") != "ax,ay" || strings.Join(fk.RefColumns, ",") != "x,y" {
				t.Fatalf("fk %+v", fk)
			}
			bobCookie, bs := login(t, h, fmt.Sprintf(`{"server":%q,"user":"bob","password":%q}`, name, itPassword()))
			bob := &client{t: t, h: h, cookie: bobCookie, csrf: bs.CSRF}
			d.Tables = nil
			if code := bob.do("GET", "/api/databases/"+db+"/diagram", "", &d); code != 200 || len(d.Tables) != 0 {
				t.Fatalf("bob sees %s %d %+v", db, code, d.Tables)
			}
		})
	}
}
