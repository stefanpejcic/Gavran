// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"testing"
)

func TestIntegrationServerPages(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			type listing struct {
				SQL     string
				Columns []string
				Rows    [][]*string
			}
			find := func(l listing, name string) string {
				for _, r := range l.Rows {
					if r[0] != nil && *r[0] == name && r[1] != nil {
						return *r[1]
					}
				}
				return ""
			}
			var l listing
			for _, what := range []string{"variables", "status", "charsets", "collations", "engines", "plugins", "processes"} {
				if code := c.do("GET", "/api/server/show/"+what, "", &l); code != 200 || len(l.Rows) == 0 || len(l.Columns) < 2 {
					t.Fatalf("%s %d %+v", what, code, l)
				}
			}
			c.do("GET", "/api/server/show/variables", "", &l)
			if find(l, "version") == "" {
				t.Errorf("no version variable")
			}
			c.do("GET", "/api/server/show/processes", "", &l)
			if l.Columns[0] != "Id" || len(l.Rows) == 0 {
				t.Errorf("processes %+v", l)
			}
			var res struct {
				Error  string
				Number int
			}
			if code := c.do("POST", "/api/server/processes/999999999/kill", `{"query":true}`, &res); code != 422 || res.Number != 1094 {
				t.Errorf("kill unknown %d %+v", code, res)
			}
			// alice has no replication privileges, so the server says no and the page shows why
			if code := c.do("GET", "/api/server/show/binlogs", "", &res); code != 422 {
				t.Errorf("binlogs without privilege %d %+v", code, res)
			}
			if code := c.do("GET", "/api/server/show/nope", "", nil); code != 404 {
				t.Errorf("unknown listing %d", code)
			}
		})
	}
}
