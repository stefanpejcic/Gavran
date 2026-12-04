// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

type queryResult struct {
	Results []struct {
		SQL       string
		Line      int
		Columns   []struct{ Name, Type string }
		Rows      [][]any
		Truncated bool
		Affected  *int64
		Warnings  int
		Error     *struct {
			Number   int
			SQLState string
			Message  string
		}
	}
	Stopped bool
}

func TestIntegrationQuery(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			q := func(sql, db string, confirmed bool, out any) int {
				b, _ := json.Marshal(map[string]any{"sql": sql, "database": db, "confirmed": confirmed})
				return c.do("POST", "/api/query", string(b), out)
			}

			var res queryResult
			code := q("SELECT COUNT(*) AS n FROM customers;\nSET @x = 41;\nSELECT @x + 1 AS answer, 'ћ🐦' AS s, CAST(18446744073709551615 AS UNSIGNED) AS big;\nSHOW TABLES", "shop", false, &res)
			if code != 200 || len(res.Results) != 4 || res.Stopped {
				t.Fatalf("multi %d %+v", code, res)
			}
			if res.Results[0].Rows[0][0] != "5" || res.Results[0].Columns[0].Name != "n" {
				t.Errorf("count %+v", res.Results[0])
			}
			if res.Results[1].Affected == nil || res.Results[1].Line != 2 {
				t.Errorf("set %+v", res.Results[1])
			}
			if r := res.Results[2].Rows[0]; r[0] != "42" || r[1] != "ћ🐦" || r[2] != "18446744073709551615" {
				t.Errorf("session variable or values %v", r)
			}
			if len(res.Results[3].Rows) != 6 {
				t.Errorf("show tables %v", res.Results[3].Rows)
			}

			q("SELECT 1; SELECT * FROM nope; SELECT 3", "shop", false, &res)
			if len(res.Results) != 2 || !res.Stopped || res.Results[1].Error == nil || res.Results[1].Error.Number != 1146 {
				t.Errorf("error stop %+v", res)
			}

			var e struct {
				Error      string
				Statements []string
			}
			if code := q("SELECT 1; DELETE FROM audit_log", "shop", false, &e); code != 409 || e.Error != "query.confirm" || len(e.Statements) != 1 {
				t.Errorf("confirm %d %+v", code, e)
			}
			if code := q("DELETE FROM audit_log WHERE 1 = 0", "shop", false, &res); code != 200 || *res.Results[0].Affected != 0 {
				t.Errorf("guarded delete %d", code)
			}

			q("SELECT * FROM edge_cases.wide", "", false, &res)
			if len(res.Results[0].Columns) != 151 {
				t.Errorf("wide %d", len(res.Results[0].Columns))
			}

			var cols map[string][]string
			if code := c.do("GET", "/api/databases/shop/columns", "", &cols); code != 200 || len(cols["customers"]) != 5 || cols["customers"][0] != "id" {
				t.Errorf("columns %d %v", code, cols)
			}

			// cancel from a second request while a sleep runs
			done := make(chan queryResult, 1)
			go func() {
				var r queryResult
				b, _ := json.Marshal(map[string]any{"sql": "SELECT SLEEP(20)", "id": "q1"})
				c.do("POST", "/api/query", string(b), &r)
				done <- r
			}()
			time.Sleep(700 * time.Millisecond)
			start := time.Now()
			if code := c.do("POST", "/api/query/cancel", `{"id":"q1"}`, nil); code != 204 {
				t.Errorf("cancel %d", code)
			}
			select {
			case r := <-done:
				// SLEEP returns 1 when interrupted rather than failing
				if len(r.Results) != 1 || (r.Results[0].Error == nil && fmt.Sprint(r.Results[0].Rows) != "[[1]]") {
					t.Errorf("cancelled result %+v", r)
				}
				if time.Since(start) > 5*time.Second {
					t.Error("cancel too slow")
				}
			case <-time.After(10 * time.Second):
				t.Fatal("query not cancelled")
			}
		})
	}
}

func TestIntegrationQueryTimeout(t *testing.T) {
	h, names := itServerWith(t, func(o *Options) { o.QueryTimeout = 2 * time.Second })
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			for _, q := range []string{
				// a SELECT is stopped by the server's own statement limit
				"SELECT COUNT(*) FROM information_schema.COLUMNS a, information_schema.COLUMNS b, information_schema.COLUMNS c",
				// anything else by the deadline and KILL QUERY
				"DO SLEEP(10)",
			} {
				start := time.Now()
				var res queryResult
				b, _ := json.Marshal(map[string]string{"sql": q})
				c.do("POST", "/api/query", string(b), &res)
				took := time.Since(start)
				if took > 6*time.Second {
					t.Errorf("%s ran %s past a 2s limit", q, took)
				}
				// an interrupted SLEEP may return 1 instead of failing, so only the SELECT must report an error
				if len(res.Results) != 1 || (strings.HasPrefix(q, "SELECT") && res.Results[0].Error == nil) {
					t.Errorf("%s: no error after %s: %+v", q, took, res)
				}
			}
			// the session's pool still works afterwards
			var res queryResult
			c.do("POST", "/api/query", `{"sql":"SELECT 1"}`, &res)
			if len(res.Results) != 1 || res.Results[0].Error != nil {
				t.Errorf("after timeout %+v", res)
			}
		})
	}
}
