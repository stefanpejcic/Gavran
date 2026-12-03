// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

func (c *client) export(path string) []byte {
	c.t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.AddCookie(c.cookie)
	rec := serve(c.h, r)
	if rec.Code != 200 {
		c.t.Fatalf("export %s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.Bytes()
}

type importLine struct {
	Done  *struct{ Statements int }
	Error *struct {
		Statement, Line int
		Number          int
		Message, SQL    string
	}
}

func (c *client) importFile(path string, body []byte) importLine {
	c.t.Helper()
	r := httptest.NewRequest("POST", path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/octet-stream")
	r.AddCookie(c.cookie)
	r.Header.Set(CSRFHeader, c.csrf)
	rec := serve(c.h, r)
	if rec.Code != 200 {
		c.t.Fatalf("import %s: %d %s", path, rec.Code, rec.Body)
	}
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	var last importLine
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		c.t.Fatalf("import answer %q", rec.Body)
	}
	return last
}

// fingerprint is every table's checksum and definition, to compare a copy with its source.
func (c *client) fingerprint(db string, tables []string) map[string]string {
	c.t.Helper()
	out := map[string]string{}
	for _, t := range tables {
		var res queryResult
		n := dialect.QuoteIdent(db) + "." + dialect.QuoteIdent(t)
		// definitions are compared through a digest, since a wide table's CREATE is longer than a result cell shows
		q := "SET SESSION group_concat_max_len = 1000000; CHECKSUM TABLE " + n + "; SELECT COUNT(*) FROM " + n +
			"; SELECT MD5(GROUP_CONCAT(COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, IFNULL(COLUMN_DEFAULT, '~'), EXTRA, COLUMN_COMMENT ORDER BY ORDINAL_POSITION)) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = " +
			dialect.QuoteString(db) + " AND TABLE_NAME = " + dialect.QuoteString(t) +
			"; SELECT MD5(IFNULL(GROUP_CONCAT(INDEX_NAME, NON_UNIQUE, COLUMN_NAME ORDER BY INDEX_NAME, SEQ_IN_INDEX), '')) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = " +
			dialect.QuoteString(db) + " AND TABLE_NAME = " + dialect.QuoteString(t)
		b, _ := json.Marshal(map[string]string{"sql": q})
		c.do("POST", "/api/query", string(b), &res)
		if len(res.Results) != 5 || res.Stopped {
			c.t.Fatalf("fingerprint %s.%s: %+v", db, t, res)
		}
		out[t] = fmt.Sprint(res.Results[1].Rows[0][1], "|", res.Results[2].Rows[0][0], "|", res.Results[3].Rows[0][0], "|", res.Results[4].Rows[0][0])
	}
	return out
}

func TestIntegrationDumpRoundTrip(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			suffix := strings.NewReplacer(".", "_", ":", "_").Replace(name)

			for _, src := range []string{"shop", "edge_cases"} {
				var tables []struct {
					Name string
					View bool
				}
				c.do("GET", "/api/databases/"+src+"/tables", "", &tables)
				var plain []string
				for _, tb := range tables {
					if !tb.View {
						plain = append(plain, tb.Name)
					}
				}
				dst := "alice_rt_" + src + "_" + suffix
				c.do("DELETE", "/api/databases/"+dst, "", nil)
				c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q}`, dst), nil)

				gz := c.export("/api/databases/" + src + "/export?format=sql&gzip=1")
				zr, err := gzip.NewReader(bytes.NewReader(gz))
				if err != nil {
					t.Fatal(err)
				}
				sqlText, _ := io.ReadAll(zr)
				if !strings.Contains(string(sqlText), "-- Dump completed") || strings.Contains(string(sqlText), "DEFINER=") {
					t.Errorf("%s dump incomplete or keeps DEFINER", src)
				}
				res := c.importFile("/api/databases/"+dst+"/import?format=sql", gz)
				if res.Done == nil {
					t.Fatalf("%s import failed: %+v", src, res.Error)
				}
				want := c.fingerprint(src, plain)
				got := c.fingerprint(dst, plain)
				for _, tb := range plain {
					if w := want[tb]; got[tb] != w {
						t.Errorf("%s.%s differs after round trip\n src %s\n dst %s", src, tb, w, got[tb])
					}
				}
				if src == "shop" {
					var cnt queryResult
					c.do("POST", "/api/query", `{"sql":"SELECT COUNT(*) FROM `+dst+`.order_totals"}`, &cnt)
					if len(cnt.Results) != 1 || cnt.Results[0].Error != nil {
						t.Errorf("view not restored %+v", cnt)
					}
					var st struct{ Triggers []struct{ Name string } }
					c.do("GET", "/api/databases/"+dst+"/tables/orders/structure", "", &st)
					if len(st.Triggers) != 1 {
						t.Errorf("trigger not restored")
					}

					// CSV of one table into an empty copy of it
					csvData := c.export("/api/databases/shop/export?format=csv&tables=" + url.QueryEscape(`["customers"]`))
					if !strings.HasPrefix(string(csvData), "id,email,name,city,created_at\n") {
						t.Errorf("csv header %q", csvData[:40])
					}
					if _, err := c.raw("TRUNCATE TABLE `" + dst + "`.order_items"); err != nil {
						t.Fatal(err)
					}
					if _, err := c.raw("DELETE FROM `" + dst + "`.orders"); err != nil {
						t.Fatal(err)
					}
					if _, err := c.raw("DELETE FROM `" + dst + "`.customers"); err != nil {
						t.Fatal(err)
					}
					if res := c.importFile("/api/databases/"+dst+"/import?format=csv&table=customers", csvData); res.Done == nil || res.Done.Statements != 5 {
						t.Fatalf("csv import %+v", res.Error)
					}
					if a, b := c.fingerprint("shop", []string{"customers"}), c.fingerprint(dst, []string{"customers"}); a["customers"] != b["customers"] {
						t.Errorf("csv round trip\n%s\n%s", a, b)
					}
					// JSON and XLSX of the same table load back to the same rows
					for _, format := range []string{"json", "xlsx"} {
						data := c.export("/api/databases/shop/export?format=" + format + "&tables=" + url.QueryEscape(`["customers"]`))
						if _, err := c.raw("DELETE FROM `" + dst + "`.customers"); err != nil {
							t.Fatal(err)
						}
						if res := c.importFile("/api/databases/"+dst+"/import?format="+format+"&table=customers", data); res.Done == nil || res.Done.Statements != 5 {
							t.Fatalf("%s import %+v", format, res.Error)
						}
						if a, b := c.fingerprint("shop", []string{"customers"}), c.fingerprint(dst, []string{"customers"}); a["customers"] != b["customers"] {
							t.Errorf("%s round trip\n%s\n%s", format, a, b)
						}
					}
					if res := c.importFile("/api/databases/"+dst+"/import?format=json&table=customers", []byte(`[{"id": 99, "nope": 1}]`)); res.Error == nil || !strings.Contains(res.Error.Message, `unknown column "nope"`) || res.Error.Line != 1 {
						t.Errorf("unknown column %+v", res.Error)
					}

					// a selection of rows
					var sel struct{ Error string }
					if code := c.do("POST", "/api/databases/shop/tables/customers/rows/export", `{"keys":[["1"],["3"]],"format":"bogus"}`, &sel); code != 400 {
						t.Errorf("bad format %d", code)
					}
					rr := httptest.NewRequest("POST", "/api/databases/shop/tables/customers/rows/export", strings.NewReader(`{"keys":[["1"],["3"]],"format":"csv"}`))
					rr.Header.Set("Content-Type", "application/json")
					rr.AddCookie(c.cookie)
					rr.Header.Set(CSRFHeader, c.csrf)
					rec := serve(c.h, rr)
					if lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n"); rec.Code != 200 || len(lines) != 3 || !strings.HasPrefix(lines[2], "3,") {
						t.Errorf("selection %d %q", rec.Code, rec.Body)
					}

					// a failing statement is reported with its number and line
					res := c.importFile("/api/databases/"+dst+"/import?format=sql", []byte("SELECT 1;\n\nINSERT INTO nope VALUES (1);\nSELECT 3;"))
					if res.Error == nil || res.Error.Statement != 2 || res.Error.Line != 3 || res.Error.Number != 1146 {
						t.Errorf("failure %+v", res.Error)
					}
				}
				if !t.Failed() {
					c.do("DELETE", "/api/databases/"+dst, "", nil)
				}
			}
		})
	}
}
