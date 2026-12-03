// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type page struct {
	Rows  [][]any
	Keys  [][]any
	Total int64
	Exact bool
	SQL   string
}

func TestIntegrationRows(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			base := "/api/databases/edge_cases/tables/"

			var fv struct {
				Display string
				Columns []string
				Values  []struct {
					Value string
					Label *string
				}
			}
			fkURL := "/api/databases/shop/tables/orders/fk-values?column=customer_id"
			if code := c.do("GET", fkURL+"&q=marko", "", &fv); code != 200 || fv.Display != "email" || len(fv.Values) != 1 || *fv.Values[0].Label != "marko@example.com" ||
				len(fv.Columns) != 3 {
				t.Fatalf("fk values %d %+v", code, fv)
			}
			if c.do("GET", fkURL+"&display=name", "", &fv); fv.Display != "name" || len(fv.Values) < 4 || fv.Values[0].Value != "1" || *fv.Values[0].Label != "Ana Petrović" {
				t.Fatalf("fk values by name %+v", fv)
			}
			if code := c.do("GET", "/api/databases/shop/tables/orders/fk-values?column=note", "", nil); code != 404 {
				t.Fatalf("not a foreign key %d", code)
			}

			var p page
			if code := c.do("POST", base+"numbers/rows/query", `{"sort":{"column":"id"}}`, &p); code != 200 || len(p.Rows) != 3 || !p.Exact || p.Total != 3 {
				t.Fatalf("numbers %d %+v", code, p)
			}
			if p.Rows[0][1] != "18446744073709551615" || p.Rows[0][2] != "-9223372036854775808" || p.Rows[1][1] != "9007199254740993" {
				t.Errorf("big numbers lost digits: %v %v", p.Rows[0], p.Rows[1])
			}
			if p.Rows[0][7] != "1010101010" || p.Rows[2][7] != nil {
				t.Errorf("bit %v %v", p.Rows[0][7], p.Rows[2][7])
			}
			if !strings.HasPrefix(fmt.Sprint(p.Rows[0][3]), "99999999999999999999999999999999999.99999") {
				t.Errorf("decimal %v", p.Rows[0][3])
			}

			c.do("POST", base+"blobs/rows/query", `{"sort":{"column":"id"}}`, &p)
			blob, _ := p.Rows[1][3].(map[string]any)
			if blob["size"] != float64(70000) || len(blob["hex"].(string)) != 128 {
				t.Errorf("blob preview %v", p.Rows[1][3])
			}
			if p.Rows[0][1].(map[string]any)["hex"] != "00ff10ab" {
				t.Errorf("binary %v", p.Rows[0][1])
			}

			r := httptest.NewRequest("GET", base+"blobs/rows/value?column=data&key="+url.QueryEscape(`["2"]`), nil)
			r.AddCookie(cookie)
			rec := serve(h, r)
			if rec.Code != 200 || rec.Body.Len() != 70000 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
				t.Errorf("download %d %d %v", rec.Code, rec.Body.Len(), rec.Header())
			}

			c.do("POST", base+"legacy_cp1250/rows/query", `{"filters":[{"column":"name","op":"starts","value":"Č"}]}`, &p)
			if len(p.Rows) != 1 || p.Rows[0][1] != "Čačak" {
				t.Errorf("cp1250 %v", p.Rows)
			}
			c.do("POST", base+"emoji/rows/query", `{"filters":[{"column":"id","op":"eq","value":"1"}]}`, &p)
			if len(p.Rows) != 1 || p.Rows[0][1] != "raven 🐦‍⬛ and pigeon 🕊️" {
				t.Errorf("emoji %v", p.Rows)
			}
			c.do("POST", base+"zero_dates/rows/query", `{"sort":{"column":"id"}}`, &p)
			if p.Rows[0][1] != "0000-00-00" || p.Rows[0][2] != "0000-00-00 00:00:00" {
				t.Errorf("zero dates %v", p.Rows[0])
			}
			c.do("POST", base+"geo/rows/query", `{}`, &p)
			if p.Rows[0][1] != "POINT(20.46 44.81)" {
				t.Errorf("point %v", p.Rows[0])
			}
			c.do("POST", base+"wide/rows/query", `{"limit":2}`, &p)
			if len(p.Rows) != 2 || len(p.Rows[0]) != 151 || p.Total != 3 {
				t.Errorf("wide %d %d", len(p.Rows), len(p.Rows[0]))
			}

			var st struct {
				Key         []string
				ForeignKeys []struct{ RefTable string }
				Triggers    []struct{ Name string }
			}
			c.do("GET", base+"no_primary_key/structure", "", &st)
			if st.Key != nil {
				t.Errorf("no pk key %v", st.Key)
			}
			var e struct{ Error string }
			if code := c.do("POST", base+"no_primary_key/rows/update", `{"key":["1"],"values":{"b":"x"}}`, &e); code != 409 || e.Error != "browse.read_only" {
				t.Errorf("read-only update %d %+v", code, e)
			}
			c.do("GET", base+"unique_not_null/structure", "", &st)
			if strings.Join(st.Key, ",") != "code" {
				t.Errorf("unique key %v", st.Key)
			}
			c.do("GET", "/api/databases/shop/tables/orders/structure", "", &st)
			if len(st.ForeignKeys) != 1 || st.ForeignKeys[0].RefTable != "customers" || len(st.Triggers) != 1 {
				t.Errorf("orders structure %+v", st)
			}
			if code := c.do("GET", "/api/databases/shop/tables/nope/structure", "", &e); code != 404 {
				t.Errorf("missing table %d", code)
			}

			// changes go to a database of alice's own
			db := "alice_rows_" + strings.NewReplacer(".", "_", ":", "_").Replace(name)
			c.do("DELETE", "/api/databases/"+db, "", nil)
			c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, db), nil)
			defer c.do("DELETE", "/api/databases/"+db, "", nil)
			_, err := c.raw(fmt.Sprintf("CREATE TABLE `%s`.items (tenant INT NOT NULL, code VARCHAR(10) NOT NULL, qty INT NULL, data BLOB NULL, PRIMARY KEY (tenant, code))", db))
			if err != nil {
				t.Fatal(err)
			}
			rows := "/api/databases/" + db + "/tables/items/rows"
			var ch struct {
				SQL      string
				Affected int64
			}
			for _, v := range []string{
				`{"values":{"tenant":"1","code":"a","qty":"5","data":"0xCAFE"}}`,
				`{"values":{"tenant":"1","code":"b","qty":null}}`,
				`{"values":{"tenant":"2","code":"a","qty":"7"}}`,
			} {
				if code := c.do("POST", rows, v, &ch); code != 201 || ch.Affected != 1 {
					t.Fatalf("insert %s: %d %+v", v, code, ch)
				}
			}
			if !strings.Contains(ch.SQL, "VALUES ('2', 'a', '7')") {
				t.Errorf("insert sql %s", ch.SQL)
			}
			if code := c.do("POST", rows+"/update", `{"key":["1","b"],"values":{"qty":"9"}}`, &ch); code != 200 || ch.Affected != 1 {
				t.Errorf("update %d %+v", code, ch)
			}
			c.do("POST", rows+"/query", `{"filters":[{"column":"qty","op":"ge","value":"7"}],"sort":{"column":"qty","desc":true}}`, &p)
			if len(p.Rows) != 2 || p.Rows[0][2] != "9" || len(p.Keys) != 2 || p.Keys[0][1] != "b" {
				t.Errorf("after update %+v", p)
			}
			if code := c.do("POST", rows+"/delete", `{"keys":[["1","a"],["2","a"]]}`, &ch); code != 200 || ch.Affected != 2 {
				t.Errorf("delete %d %+v", code, ch)
			}
			c.do("POST", rows+"/query", `{}`, &p)
			if p.Total != 1 {
				t.Errorf("left %d", p.Total)
			}
			if code := c.do("POST", rows, `{"values":{"tenant":"1","code":"b"}}`, &e); code != 422 || e.Error != "db.error" {
				t.Errorf("duplicate key %d %+v", code, e)
			}
		})
	}
}
