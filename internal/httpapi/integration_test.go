// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
)

// itServer serves the real API in list mode over every server in GAVRAN_IT_SERVERS; without it the tests skip.
func itServer(t *testing.T) (http.Handler, []string) {
	t.Helper()
	return itServerWith(t, func(*Options) {})
}

// itServerWith is itServer with options changed, such as a short query timeout.
func itServerWith(t *testing.T, change func(*Options)) (http.Handler, []string) {
	t.Helper()
	v := os.Getenv("GAVRAN_IT_SERVERS")
	if v == "" {
		t.Skip("GAVRAN_IT_SERVERS not set")
	}
	var servers []config.Server
	var names []string
	for _, a := range strings.Split(v, ",") {
		h, p, _ := net.SplitHostPort(strings.TrimSpace(a))
		port, _ := strconv.Atoi(p)
		servers = append(servers, config.Server{Name: a, Host: h, Port: port})
		names = append(names, a)
	}
	pool := dbx.NewPool(time.Minute)
	t.Cleanup(pool.Close)
	o := Options{
		Static: testFS, Codec: testCodec(t), Opener: &dbx.Connector{TLS: config.TLSNone}, Pool: pool,
		Mode: config.ModeList, Servers: servers, SessionTTL: time.Hour,
	}
	change(&o)
	return New(o), names
}

func itPassword() string {
	if p := os.Getenv("E2E_PASSWORD"); p != "" {
		return p
	}
	return "user-e2e-only"
}

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
	csrf   string
}

func (c *client) do(method, path, body string, out any) int {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.AddCookie(c.cookie)
	r.Header.Set(CSRFHeader, c.csrf)
	rec := serve(c.h, r)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
	}
	return rec.Code
}

// raw runs SQL as the logged-in user straight through the pool, for test setup only.
func (c *client) raw(q string) (int64, error) {
	c.t.Helper()
	var body struct {
		Results []struct{ Error *struct{ Message string } }
	}
	b, _ := json.Marshal(map[string]any{"sql": q, "confirmed": true})
	code := c.do("POST", "/api/query", string(b), &body)
	if code != 200 {
		return 0, fmt.Errorf("query %d", code)
	}
	for _, r := range body.Results {
		if r.Error != nil {
			return 0, fmt.Errorf("%s", r.Error.Message)
		}
	}
	return 0, nil
}

func TestIntegrationNavigation(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}

			var info struct {
				Name, Account string
				Server        struct{ Flavor string }
			}
			if code := c.do("GET", "/api/server", "", &info); code != 200 || info.Account != "alice@%" || info.Name == "" {
				t.Errorf("server %d %+v", code, info)
			}

			var full struct {
				Server struct {
					Version, Account, User, Charset, Collation string
					Port, Protocol                             int
					Uptime                                     int64
				}
				App struct{ Go string }
			}
			if code := c.do("GET", "/api/server/info", "", &full); code != 200 || full.Server.Account != "alice@%" || !strings.HasPrefix(full.Server.User, "alice@") ||
				full.Server.Version == "" || full.Server.Charset == "" || full.Server.Port != 3306 || full.Server.Protocol != 10 || full.Server.Uptime <= 0 || full.App.Go == "" {
				t.Errorf("server info %d %+v", code, full)
			}

			var dbs []struct {
				Name   string
				Tables int
			}
			c.do("GET", "/api/databases", "", &dbs)
			found := false
			for _, d := range dbs {
				found = found || d.Name == "edge_cases" && d.Tables > 10
			}
			if !found {
				t.Errorf("databases %+v", dbs)
			}

			var tables []struct{ Name string }
			if code := c.do("GET", "/api/databases/edge_cases/tables", "", &tables); code != 200 || len(tables) < 10 {
				t.Errorf("tables %d %d", code, len(tables))
			}

			db := "alice_it`" + strings.ReplaceAll(name, ":", "_")
			path := "/api/databases/" + url.PathEscape(db)
			c.do("DELETE", path, "", nil)
			var res struct{ SQL string }
			if code := c.do("POST", "/api/databases", fmt.Sprintf(`{"name":%q,"collation":"utf8mb4_general_ci"}`, db), &res); code != 201 || !strings.HasPrefix(res.SQL, "CREATE DATABASE `alice_it``") {
				t.Fatalf("create %d %+v", code, res)
			}
			if code := c.do("GET", path+"/tables", "", &tables); code != 200 || len(tables) != 0 {
				t.Errorf("new db tables %d %v", code, tables)
			}
			if code := c.do("DELETE", path, "", &res); code != 200 || !strings.HasPrefix(res.SQL, "DROP DATABASE") {
				t.Errorf("drop %d %+v", code, res)
			}

			var e struct {
				Error  string
				Number int
			}
			if code := c.do("POST", "/api/databases", `{"name":"not_allowed_db"}`, &e); code != 422 || e.Error != "db.error" || e.Number != 1044 {
				t.Errorf("forbidden create %d %+v", code, e)
			}

			var colls struct {
				Default    string
				Collations []struct{ Name string }
			}
			if code := c.do("GET", "/api/collations", "", &colls); code != 200 || colls.Default == "" || len(colls.Collations) < 50 {
				t.Errorf("collations %d %s %d", code, colls.Default, len(colls.Collations))
			}
		})
	}
}
