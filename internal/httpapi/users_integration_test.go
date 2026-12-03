// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntegrationUsers(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"carol","password":%q}`, name, itPassword()))
			c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			var res struct{ SQL, Error, Message string }
			acc := `"user":"gvt_o'k","host":"%"`
			c.do("POST", "/api/users/drop", `{`+acc+`}`, nil)
			c.do("POST", "/api/users/drop", `{"user":"gvt_renamed","host":"localhost"}`, nil)
			c.do("POST", "/api/users/drop", `{"user":"gvt_role","host":"%"}`, nil)
			c.do("POST", "/api/users/drop", `{"user":"gvt_role","host":"","role":true}`, nil)
			defer c.do("POST", "/api/users/drop", `{"user":"gvt_renamed","host":"localhost"}`, nil)
			defer c.do("POST", "/api/users/drop", `{"user":"gvt_role","host":"%"}`, nil)
			defer c.do("POST", "/api/users/drop", `{"user":"gvt_role","host":"","role":true}`, nil)

			if code := c.do("POST", "/api/users/create", `{`+acc+`,"password":"p'w\\x","preview":true}`, &res); code != 200 || !strings.HasSuffix(res.SQL, "'********'") {
				t.Fatalf("preview %d %+v", code, res)
			}
			if code := c.do("POST", "/api/users/create", `{`+acc+`,"password":"p'w\\x"}`, &res); code != 200 {
				t.Fatalf("create %d %+v", code, res)
			}
			var list []struct {
				User, Host                    string
				Locked, Role, Password, Grant bool
				Global                        string
			}
			c.do("GET", "/api/users", "", &list)
			found := false
			for _, a := range list {
				found = found || a.User == "gvt_o'k" && a.Host == "%" && !a.Role && a.Password && !a.Grant && a.Global == "USAGE"
				if a.User == "root" && a.Host == "localhost" && (a.Global != "ALL PRIVILEGES" || !a.Grant) {
					t.Fatalf("root %+v", a)
				}
			}
			if !found {
				t.Fatalf("account not listed %+v", list)
			}
			// the new account logs in with the password exactly as typed
			login(t, h, fmt.Sprintf(`{"server":%q,"user":"gvt_o'k","password":"p'w\\x"}`, name))

			for _, g := range []string{
				`{"privileges":["SELECT","INSERT"],"database":"shop"}`,
				`{"privileges":["UPDATE"],"database":"shop","table":"customers","columns":["city"]}`,
			} {
				if code := c.do("POST", "/api/users/grant", `{`+acc+`,"grant":`+g+`}`, &res); code != 200 {
					t.Fatalf("grant %s %d %+v", g, code, res)
				}
			}
			type holder struct {
				User, Host, Level, On, Privileges string
				Grant                             bool
			}
			has := func(list []holder, level, privs string) bool {
				for _, x := range list {
					if x.User == "gvt_o'k" && x.Host == "%" && x.Level == level && x.Privileges == privs {
						return true
					}
				}
				return false
			}
			var holders []holder
			if code := c.do("GET", "/api/databases/shop/privileges", "", &holders); code != 200 || !has(holders, "database", "SELECT, INSERT") {
				t.Fatalf("database privileges %d %+v", code, holders)
			}
			for _, x := range holders {
				if x.Level == "global" && x.Privileges == "USAGE" {
					t.Fatalf("an account without global privileges is listed %+v", x)
				}
			}
			if code := c.do("GET", "/api/databases/shop/tables/customers/privileges", "", &holders); code != 200 || !has(holders, "column", "UPDATE (`city`)") || !has(holders, "database", "SELECT, INSERT") {
				t.Fatalf("table privileges %d %+v", code, holders)
			}
			if code := c.do("GET", "/api/databases/shop/tables/orders/privileges", "", &holders); code != 200 || has(holders, "column", "UPDATE (`city`)") {
				t.Fatalf("other table privileges %d %+v", code, holders)
			}
			var gr struct {
				Grants []struct {
					Text      string
					Revocable bool
				}
			}
			c.do("GET", "/api/users/grants?user=gvt_o%27k&host=%25", "", &gr)
			if len(gr.Grants) != 3 || !strings.Contains(gr.Grants[2].Text+gr.Grants[1].Text, "UPDATE (`city`)") {
				t.Fatalf("grants %+v", gr)
			}
			line := -1
			for i, g := range gr.Grants {
				if strings.Contains(g.Text, "SELECT, INSERT") {
					line = i
				}
			}
			if code := c.do("POST", "/api/users/revoke", fmt.Sprintf(`{%s,"line":%d}`, acc, line), &res); code != 200 || !strings.HasPrefix(res.SQL, "REVOKE SELECT, INSERT ON `shop`.*") {
				t.Fatalf("revoke %d %+v", code, res)
			}
			c.do("GET", "/api/users/grants?user=gvt_o%27k&host=%25", "", &gr)
			if len(gr.Grants) != 2 {
				t.Fatalf("after revoke %+v", gr)
			}
			if code := c.do("POST", "/api/users/option", `{`+acc+`,"option":"lock"}`, &res); code != 200 {
				t.Fatalf("lock %d %+v", code, res)
			}
			if code, _ := tryLogin(h, fmt.Sprintf(`{"server":%q,"user":"gvt_o'k","password":"p'w\\x"}`, name)); code == 200 {
				t.Fatalf("locked account logged in")
			}
			c.do("POST", "/api/users/option", `{`+acc+`,"option":"unlock"}`, nil)
			if code := c.do("POST", "/api/users/rename", `{`+acc+`,"to":{"user":"gvt_renamed","host":"localhost"}}`, &res); code != 200 {
				t.Fatalf("rename %d %+v", code, res)
			}
			if code := c.do("POST", "/api/users/role", `{"name":"gvt_role"}`, &res); code != 200 {
				t.Fatalf("role %d %+v", code, res)
			}
			c.do("GET", "/api/users", "", &list)
			roleHost, roleListed := "", false
			for _, a := range list {
				if a.User == "gvt_role" && a.Role {
					roleHost, roleListed = a.Host, true
				}
			}
			if !roleListed {
				t.Fatalf("role not marked %+v", list)
			}
			role := fmt.Sprintf(`"user":"gvt_role","host":%q,"role":true`, roleHost)
			if code := c.do("POST", "/api/users/grant", `{`+role+`,"grant":{"privileges":["SELECT"],"database":"edge_cases"}}`, &res); code != 200 {
				t.Fatalf("grant to role %d %+v", code, res)
			}
			if code := c.do("POST", "/api/users/grant-role", `{"user":"gvt_renamed","host":"localhost","grantRole":{`+role+`}}`, &res); code != 200 {
				t.Fatalf("grant role %d %+v", code, res)
			}
			if code := c.do("POST", "/api/users/drop", `{"user":"gvt_renamed","host":"localhost"}`, &res); code != 200 {
				t.Fatalf("drop %d %+v", code, res)
			}
			// alice may not read mysql.user, and the server says so
			ac, as := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, name, itPassword()))
			alice := &client{t: t, h: h, cookie: ac, csrf: as.CSRF}
			if code := alice.do("GET", "/api/users", "", &res); code != 422 {
				t.Fatalf("alice lists users %d %+v", code, res)
			}
		})
	}
}

// tryLogin is login that reports the status instead of failing the test.
func tryLogin(h http.Handler, body string) (int, string) {
	rec := serve(h, jsonReq("POST", "/api/login", body))
	return rec.Code, rec.Body.String()
}

// send is do that returns the whole response, for its cookies.
func (c *client) send(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(c.cookie)
	r.Header.Set(CSRFHeader, c.csrf)
	return serve(c.h, r)
}

func TestIntegrationOwnPassword(t *testing.T) {
	h, names := itServer(t)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"carol","password":%q}`, name, itPassword()))
			admin := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}
			admin.do("POST", "/api/users/drop", `{"user":"gvt_self","host":"%"}`, nil)
			defer admin.do("POST", "/api/users/drop", `{"user":"gvt_self","host":"%"}`, nil)
			admin.do("POST", "/api/users/create", `{"user":"gvt_self","host":"%","password":"first-pass"}`, nil)

			uc, us := login(t, h, fmt.Sprintf(`{"server":%q,"user":"gvt_self","password":"first-pass"}`, name))
			u := &client{t: t, h: h, cookie: uc, csrf: us.CSRF}
			rec := u.send("POST", "/api/account/password", `{"password":"second-pass"}`)
			if rec.Code != 200 {
				t.Fatalf("own password %d %s", rec.Code, rec.Body)
			}
			for _, ck := range rec.Result().Cookies() {
				if ck.Name == SessionCookie {
					u.cookie = ck
				}
			}
			if code := u.do("GET", "/api/server", "", nil); code != 200 {
				t.Fatalf("session after the change %d", code)
			}
			if code, _ := tryLogin(h, fmt.Sprintf(`{"server":%q,"user":"gvt_self","password":"first-pass"}`, name)); code == 200 {
				t.Fatalf("old password still works")
			}
			login(t, h, fmt.Sprintf(`{"server":%q,"user":"gvt_self","password":"second-pass"}`, name))
		})
	}
}
