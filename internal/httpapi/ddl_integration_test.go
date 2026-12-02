// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type itStructure struct {
	Columns []struct {
		Name, Type, Extra, Collation, Comment string
		Nullable, Generated                   bool
		Default                               *string
	}
	Indexes     []struct{ Name string }
	ForeignKeys []struct{ Name string }
	Definitions []json.RawMessage
	Options     struct{ Engine, Collation, Comment string }
}

func TestIntegrationDDL(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			db := "alice_ddl_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil); code != 201 {
				t.Fatalf("create db %d", code)
			}
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			api := "/api/databases/" + db + "/tables"

			var res struct{ SQL, Error, Message string }
			create := `{"name":"parent","columns":[{"name":"id","type":"int unsigned","autoIncrement":true}],
				"indexes":[{"kind":"primary","columns":[{"column":"id"}]}],"options":{"engine":"InnoDB","collation":"utf8mb4_unicode_ci"}}`
			if code := c.do("POST", api, create, &res); code != 201 {
				t.Fatalf("create parent %d %+v", code, res)
			}
			create = `{"name":"items","preview":true,"columns":[
				{"name":"id","type":"INT","autoIncrement":true},
				{"name":"parent_id","type":"int unsigned","nullable":true,"default":{"kind":"null"}},
				{"name":"title","type":"varchar(100)","default":{"kind":"value","value":"it's new"},"comment":"the title"},
				{"name":"status","type":"enum('a','b''c')","default":{"kind":"value","value":"a"}},
				{"name":"price","type":"decimal(10,2)","default":{"kind":"value","value":"0.00"}},
				{"name":"qty","type":"int","default":{"kind":"value","value":"1"}},
				{"name":"total","type":"decimal(12,2)","nullable":true,"generated":{"expression":"price * qty","stored":true}},
				{"name":"created","type":"timestamp","default":{"kind":"expression","value":"CURRENT_TIMESTAMP"},"onUpdateNow":true},
				{"name":"code","type":"varchar(10)","collation":"utf8mb4_bin","nullable":true}],
				"indexes":[{"kind":"primary","columns":[{"column":"id"}]},{"name":"idx_title","columns":[{"column":"title","length":10}]}],
				"foreignKeys":[{"name":"fk_parent","columns":["parent_id"],"refTable":"parent","refColumns":["id"],"onDelete":"SET NULL"}],
				"options":{"comment":"test table"}}`
			if code := c.do("POST", api, create, &res); code != 200 || !strings.HasPrefix(res.SQL, "CREATE TABLE") {
				t.Fatalf("preview %d %+v", code, res)
			}
			var tables []struct{ Name string }
			c.do("GET", api, "", &tables)
			if len(tables) != 1 {
				t.Errorf("preview created the table: %v", tables)
			}
			if code := c.do("POST", api, strings.Replace(create, `"preview":true,`, "", 1), &res); code != 201 {
				t.Fatalf("create %d %+v", code, res)
			}

			base := api + "/items"
			var before itStructure
			c.do("GET", base+"/structure", "", &before)
			if len(before.Columns) != 9 || len(before.Definitions) != 9 || before.Options.Comment != "test table" || before.Options.Engine != "InnoDB" {
				t.Fatalf("structure %+v", before)
			}

			// every column written back unchanged must stay the same
			var ops []string
			for i, def := range before.Definitions {
				ops = append(ops, fmt.Sprintf(`{"op":"change_column","name":%q,"column":%s}`, before.Columns[i].Name, def))
			}
			if code := c.do("POST", base+"/alter", `{"ops":[`+strings.Join(ops, ",")+`]}`, &res); code != 200 {
				t.Fatalf("round trip %d %+v", code, res)
			}
			var after itStructure
			c.do("GET", base+"/structure", "", &after)
			if !reflect.DeepEqual(before.Columns, after.Columns) {
				t.Errorf("round trip changed columns\nbefore %+v\nafter  %+v\n%s", before.Columns, after.Columns, res.SQL)
			}

			alter := `{"ops":[
				{"op":"add_column","column":{"name":"ref","type":"varchar(20)","nullable":true},"position":{"after":"id"}},
				{"op":"change_column","name":"code","column":{"name":"sku","type":"varchar(20)","nullable":true},"position":{"first":true}},
				{"op":"drop_column","name":"qty"},
				{"op":"add_index","index":{"name":"uq_ref","kind":"unique","columns":[{"column":"ref"}]}},
				{"op":"drop_index","name":"idx_title"},
				{"op":"options","options":{"collation":"utf8mb4_general_ci","convert":true,"comment":"changed"}}]}`
			if code := c.do("POST", base+"/alter", alter, &res); code != 422 {
				// qty is used by the generated column, so MySQL refuses; the error passes through
				t.Errorf("dropping a used column %d %+v", code, res)
			}
			alter = strings.Replace(alter, `{"op":"drop_column","name":"qty"},`, `{"op":"drop_column","name":"total"},`, 1)
			if code := c.do("POST", base+"/alter", alter, &res); code != 200 {
				t.Fatalf("alter %d %+v", code, res)
			}
			c.do("GET", base+"/structure", "", &after)
			if after.Columns[0].Name != "sku" || after.Columns[2].Name != "ref" || after.Options.Comment != "changed" || after.Options.Collation != "utf8mb4_general_ci" {
				t.Errorf("after alter %+v", after)
			}

			if code := c.do("POST", base+"/alter", `{"ops":[{"op":"add_column","column":{"name":"x","type":"int; DROP TABLE parent"}}]}`, &res); code != 400 || res.Error != "ddl.invalid" {
				t.Errorf("bad type %d %+v", code, res)
			}

			c.do("POST", "/api/databases/"+db+"/tables/items/rows", `{"values":{"title":"one"}}`, nil)
			if code := c.do("POST", base+"/copy", `{"name":"items_copy","data":true}`, &res); code != 201 {
				t.Fatalf("copy %d %+v", code, res)
			}
			var p page
			c.do("POST", api+"/items_copy/rows/query", `{}`, &p)
			if p.Total != 1 {
				t.Errorf("copy rows %d", p.Total)
			}
			if code := c.do("POST", api+"/items_copy/truncate", `{}`, &res); code != 200 || res.SQL != "TRUNCATE TABLE `"+db+"`.`items_copy`" {
				t.Errorf("truncate %d %+v", code, res)
			}
			if code := c.do("POST", api+"/items_copy/rename", `{"name":"items_old"}`, &res); code != 200 {
				t.Errorf("rename %d %+v", code, res)
			}
			if code := c.do("POST", api+"/items_old/drop", `{"preview":true}`, &res); code != 200 || res.SQL != "DROP TABLE `"+db+"`.`items_old`" {
				t.Errorf("drop preview %d %+v", code, res)
			}
			if code := c.do("POST", api+"/items_old/drop", `{}`, &res); code != 200 {
				t.Errorf("drop %d %+v", code, res)
			}
			var engines []string
			if code := c.do("GET", "/api/engines", "", &engines); code != 200 || engines[0] != "InnoDB" {
				t.Errorf("engines %d %v", code, engines)
			}
		})
	}
}
