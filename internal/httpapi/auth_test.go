// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
)

type noConn struct{}

func (noConn) Connect(context.Context) (driver.Conn, error) { return nil, errors.New("no db in tests") }
func (noConn) Driver() driver.Driver                        { return nil }

type fakeOpener struct {
	users   map[string]string
	err     error
	targets []dbx.Target
}

func (f *fakeOpener) Open(_ context.Context, t dbx.Target, user, password string) (*sql.DB, error) {
	f.targets = append(f.targets, t)
	if f.err != nil {
		return nil, f.err
	}
	if p, ok := f.users[user]; ok && p == password {
		return sql.OpenDB(noConn{}), nil
	}
	return nil, fmt.Errorf("%w: Access denied", dbx.ErrInvalidCredentials)
}

func testCodec(t *testing.T) *auth.Codec {
	t.Helper()
	c, err := auth.NewCodec(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newAuthServer(t *testing.T, mutate ...func(*Options)) (http.Handler, *fakeOpener) {
	t.Helper()
	fo := &fakeOpener{users: map[string]string{"alice": "secret"}}
	pool := dbx.NewPool(time.Minute)
	t.Cleanup(pool.Close)
	o := Options{
		Version:    "t",
		Static:     testFS,
		Codec:      testCodec(t),
		Opener:     fo,
		Pool:       pool,
		Mode:       config.ModeFixed,
		Servers:    []config.Server{{Name: "db.internal", Host: "db.internal", Port: 3306}},
		SessionTTL: time.Hour,
	}
	for _, m := range mutate {
		m(&o)
	}
	return New(o), fo
}

func jsonReq(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct{ Error string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Error
}

type sessionBody struct {
	User, Server, CSRF string
}

func login(t *testing.T, h http.Handler, body string) (*http.Cookie, sessionBody) {
	t.Helper()
	rec := serve(h, jsonReq("POST", "/api/login", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("login %d %s", rec.Code, rec.Body)
	}
	var s sessionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
				t.Errorf("cookie flags %+v", c)
			}
			return c, s
		}
	}
	t.Fatal("no session cookie")
	return nil, s
}

func TestConfigEndpoint(t *testing.T) {
	h, _ := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeList
		o.Servers = []config.Server{{Name: "Main", Host: "10.0.0.5", Port: 3306}, {Name: "Backup", Host: "10.0.0.6", Port: 3307}}
	})
	rec := serve(h, httptest.NewRequest("GET", "/api/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Fatal("config must not reveal hosts")
	}
	var c struct {
		Mode    string
		Servers []string
		SSO     bool
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
	if c.Mode != "list" || len(c.Servers) != 2 || c.Servers[0] != "Main" || c.SSO {
		t.Errorf("config %+v", c)
	}

	h, _ = newAuthServer(t)
	if strings.Contains(serve(h, httptest.NewRequest("GET", "/api/config", nil)).Body.String(), "db.internal") {
		t.Error("fixed mode must not reveal the host")
	}
}

func TestLoginFixed(t *testing.T) {
	h, fo := newAuthServer(t)
	cookie, s := login(t, h, `{"user":"alice","password":"secret"}`)
	if s.User != "alice" || s.Server != "db.internal" || len(s.CSRF) < 32 {
		t.Errorf("session %+v", s)
	}
	if len(fo.targets) != 1 || fo.targets[0] != (dbx.Target{Host: "db.internal", Port: 3306}) {
		t.Errorf("targets %+v", fo.targets)
	}
	if strings.Contains(cookie.Value, "secret") {
		t.Error("password in cookie plaintext")
	}

	r := httptest.NewRequest("GET", "/api/session", nil)
	r.AddCookie(cookie)
	rec := serve(h, r)
	var got sessionBody
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got != s || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("session %d %+v", rec.Code, got)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Error("session view leaks the password")
	}
}

func TestLoginFixedIgnoresClientServer(t *testing.T) {
	h, fo := newAuthServer(t)
	login(t, h, `{"user":"alice","password":"secret","server":"evil","host":"169.254.169.254","port":80}`)
	if fo.targets[0].Host != "db.internal" {
		t.Errorf("target %+v", fo.targets[0])
	}
}

func TestLoginList(t *testing.T) {
	h, fo := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeList
		o.Servers = []config.Server{{Name: "Main", Host: "10.0.0.5", Port: 3306}, {Name: "Backup", Host: "10.0.0.6", Port: 3307}}
	})
	_, s := login(t, h, `{"server":"Backup","user":"alice","password":"secret"}`)
	if s.Server != "Backup" || fo.targets[0] != (dbx.Target{Host: "10.0.0.6", Port: 3307}) {
		t.Errorf("session %+v targets %+v", s, fo.targets)
	}
	for _, body := range []string{
		`{"server":"10.0.0.5","user":"alice","password":"secret"}`,
		`{"user":"alice","password":"secret"}`,
	} {
		rec := serve(h, jsonReq("POST", "/api/login", body))
		if rec.Code != http.StatusBadRequest || errCode(t, rec) != "auth.unknown_server" {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
}

func TestLoginAny(t *testing.T) {
	h, fo := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeAny
		o.Servers = nil
	})
	_, s := login(t, h, `{"host":"db.example.com","user":"alice","password":"secret"}`)
	if s.Server != "db.example.com:3306" || fo.targets[0] != (dbx.Target{Host: "db.example.com", Port: 3306}) {
		t.Errorf("session %+v targets %+v", s, fo.targets)
	}
	_, s = login(t, h, `{"host":"2001:db8::1","port":3307,"user":"alice","password":"secret"}`)
	if s.Server != "[2001:db8::1]:3307" {
		t.Errorf("ipv6 session %+v", s)
	}
	for _, body := range []string{
		`{"user":"alice","password":"secret"}`,
		`{"host":"db/x","user":"alice","password":"secret"}`,
		`{"host":"db.example.com:3306","user":"alice","password":"secret"}`,
		`{"host":"db.example.com","port":70000,"user":"alice","password":"secret"}`,
		`{"host":"` + strings.Repeat("a", 254) + `","user":"alice","password":"secret"}`,
	} {
		rec := serve(h, jsonReq("POST", "/api/login", body))
		if rec.Code != http.StatusBadRequest || errCode(t, rec) != "auth.invalid_host" {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
}

func TestLoginErrors(t *testing.T) {
	cases := []struct {
		err  error
		code int
		want string
	}{
		{fmt.Errorf("%w: x", dbx.ErrUnreachable), http.StatusBadGateway, "db.unreachable"},
		{fmt.Errorf("%w: x", dbx.ErrTLS), http.StatusBadGateway, "db.tls_failed"},
		{fmt.Errorf("%w: 10.0.0.1", dbx.ErrBlockedAddress), http.StatusBadRequest, "db.address_blocked"},
		{&mysql.MySQLError{Number: 1040, Message: "Too many connections"}, http.StatusBadGateway, "db.error"},
	}
	for _, tc := range cases {
		h, fo := newAuthServer(t)
		fo.err = tc.err
		rec := serve(h, jsonReq("POST", "/api/login", `{"user":"alice","password":"secret"}`))
		if rec.Code != tc.code || errCode(t, rec) != tc.want {
			t.Errorf("%v: %d %s", tc.err, rec.Code, rec.Body)
		}
	}

	h, fo := newAuthServer(t)
	fo.err = &mysql.MySQLError{Number: 1040, Message: "Too many connections"}
	rec := serve(h, jsonReq("POST", "/api/login", `{"user":"alice","password":"secret"}`))
	var body struct {
		Number  int
		Message string
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Number != 1040 || body.Message != "Too many connections" {
		t.Errorf("mysql error not passed through: %s", rec.Body)
	}
}

func TestLoginRejects(t *testing.T) {
	h, _ := newAuthServer(t)
	rec := serve(h, jsonReq("POST", "/api/login", `{"user":"alice","password":"wrong"}`))
	if rec.Code != http.StatusUnauthorized || errCode(t, rec) != "auth.invalid_credentials" {
		t.Errorf("wrong password: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "Access denied") {
		t.Error("credential errors must not echo server text")
	}
	rec = serve(h, jsonReq("POST", "/api/login", `{"user":"","password":"x"}`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty user: %d", rec.Code)
	}
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"alice","password":"secret"}`))
	r.Header.Set("Content-Type", "text/plain")
	if rec := serve(h, r); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("content type: %d", rec.Code)
	}
}

func TestEmptyPasswordAllowed(t *testing.T) {
	h, fo := newAuthServer(t)
	fo.users["nopass"] = ""
	login(t, h, `{"user":"nopass","password":""}`)
}

func TestLoginRateLimit(t *testing.T) {
	h, _ := newAuthServer(t)
	for i := 0; i < loginMaxFailures; i++ {
		r := jsonReq("POST", "/api/login", `{"user":"alice","password":"wrong"}`)
		r.RemoteAddr = fmt.Sprintf("198.51.100.%d:1234", i+1)
		serve(h, r)
	}
	// the account is locked for everyone, whatever IP they come from
	r := jsonReq("POST", "/api/login", `{"user":"alice","password":"secret"}`)
	r.RemoteAddr = "203.0.113.200:1234"
	if rec := serve(h, r); rec.Code != http.StatusTooManyRequests || errCode(t, rec) != "auth.rate_limited" {
		t.Errorf("per user: %d %s", rec.Code, rec.Body)
	}

	h, _ = newAuthServer(t)
	for i := 0; i < loginMaxFailures; i++ {
		serve(h, jsonReq("POST", "/api/login", fmt.Sprintf(`{"user":"u%d","password":"wrong"}`, i)))
	}
	if rec := serve(h, jsonReq("POST", "/api/login", `{"user":"alice","password":"secret"}`)); rec.Code != http.StatusTooManyRequests {
		t.Errorf("per ip: %d", rec.Code)
	}
}

func TestLogoutNeedsCSRF(t *testing.T) {
	h, _ := newAuthServer(t)
	cookie, s := login(t, h, `{"user":"alice","password":"secret"}`)

	r := httptest.NewRequest("POST", "/api/logout", nil)
	r.AddCookie(cookie)
	if rec := serve(h, r); rec.Code != http.StatusForbidden || errCode(t, rec) != "auth.csrf" {
		t.Fatalf("no token: %d %s", rec.Code, rec.Body)
	}
	r = httptest.NewRequest("POST", "/api/logout", nil)
	r.AddCookie(cookie)
	r.Header.Set(CSRFHeader, "wrong")
	if rec := serve(h, r); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong token: %d", rec.Code)
	}

	r = httptest.NewRequest("POST", "/api/logout", nil)
	r.AddCookie(cookie)
	r.Header.Set(CSRFHeader, s.CSRF)
	rec := serve(h, r)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body)
	}
	cleared := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("session cookie not cleared")
	}
}

func TestSessionRequired(t *testing.T) {
	h, _ := newAuthServer(t)
	rec := serve(h, httptest.NewRequest("GET", "/api/session", nil))
	if rec.Code != http.StatusUnauthorized || errCode(t, rec) != "auth.required" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	r := httptest.NewRequest("GET", "/api/session", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookie, Value: "forged"})
	if rec := serve(h, r); rec.Code != http.StatusUnauthorized {
		t.Errorf("forged: %d", rec.Code)
	}
}

func TestCrossOriginLoginRefused(t *testing.T) {
	h, _ := newAuthServer(t)
	r := jsonReq("POST", "/api/login", `{"user":"alice","password":"secret"}`)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(h, r); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site login: %d", rec.Code)
	}
}
