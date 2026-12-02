// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stefanpejcic/gavran/internal/auth"
)

const testSSOSecret = "0123456789abcdef0123456789abcdef"

type fakeTemp struct {
	created [][]string
	dropped []string
	exp     time.Time
	err     error
}

func (f *fakeTemp) Create(_ context.Context, dbs []string, exp time.Time) (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	f.created = append(f.created, dbs)
	f.exp = exp
	return "gv_temp_user", "temp-pw", nil
}

func (f *fakeTemp) Drop(_ context.Context, user string) error {
	f.dropped = append(f.dropped, user)
	return nil
}

func newSSOServer(t *testing.T) (http.Handler, *fakeOpener, *fakeTemp) {
	t.Helper()
	ft := &fakeTemp{}
	h, fo := newAuthServer(t, func(o *Options) {
		o.SSO = auth.NewSSOVerifier(testSSOSecret)
		o.TempUsers = ft
		o.SSOEnabled = true
	})
	fo.users["gv_temp_user"] = "temp-pw"
	return h, fo, ft
}

var nonceSeq int

func ssoToken(dbs ...string) string {
	nonceSeq++
	return auth.SignSSO(testSSOSecret, auth.SSOClaims{
		User: "panel-7", Databases: dbs, Expires: time.Now().Add(30 * time.Second).Unix(),
		Nonce: "nonce-0123456789-" + string(rune('a'+nonceSeq)), Lang: "sr-Latn", Theme: "dark",
	})
}

func TestSSOLogin(t *testing.T) {
	h, _, ft := newSSOServer(t)
	rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(ssoToken("alice_shop", "alice_blog")), nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("redirect %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	if len(ft.created) != 1 || strings.Join(ft.created[0], ",") != "alice_shop,alice_blog" {
		t.Errorf("created %v", ft.created)
	}
	if d := time.Until(ft.exp); d < 59*time.Minute || d > time.Hour {
		t.Errorf("temp user expiry should follow the session TTL, got %v", d)
	}
	cookies := map[string]*http.Cookie{}
	for _, c := range rec.Result().Cookies() {
		cookies[c.Name] = c
	}
	if cookies[SessionCookie] == nil || cookies["gavran_lang"].Value != "sr-Latn" || cookies["gavran_theme"].Value != "dark" {
		t.Fatalf("cookies %v", cookies)
	}

	r := httptest.NewRequest("GET", "/api/session", nil)
	r.AddCookie(cookies[SessionCookie])
	rec = serve(h, r)
	if !strings.Contains(rec.Body.String(), `"user":"gv_temp_user"`) {
		t.Errorf("session %s", rec.Body)
	}
}

func TestSSOLogoutDropsTempUser(t *testing.T) {
	h, _, ft := newSSOServer(t)
	rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(ssoToken("shop")), nil))
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			cookie = c
		}
	}
	r := httptest.NewRequest("GET", "/api/session", nil)
	r.AddCookie(cookie)
	var csrf string
	if b := serve(h, r).Body.String(); strings.Contains(b, `"csrf":"`) {
		csrf = strings.Split(strings.Split(b, `"csrf":"`)[1], `"`)[0]
	}
	r = httptest.NewRequest("POST", "/api/logout", nil)
	r.AddCookie(cookie)
	r.Header.Set(CSRFHeader, csrf)
	if rec := serve(h, r); rec.Code != http.StatusNoContent {
		t.Fatalf("logout %d", rec.Code)
	}
	if len(ft.dropped) != 1 || ft.dropped[0] != "gv_temp_user" {
		t.Errorf("dropped %v", ft.dropped)
	}
}

func TestSSOFailures(t *testing.T) {
	h, _, ft := newSSOServer(t)
	tok := ssoToken("shop")
	serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(tok), nil))
	for name, path := range map[string]string{
		"replay":  "/sso?token=" + url.QueryEscape(tok),
		"garbage": "/sso?token=abc",
		"missing": "/sso",
	} {
		rec := serve(h, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?error=auth.sso_invalid" {
			t.Errorf("%s: %d %q", name, rec.Code, rec.Header().Get("Location"))
		}
	}

	ft.err = errors.New("admin down")
	rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(ssoToken("shop")), nil))
	if rec.Header().Get("Location") != "/?error=auth.sso_failed" {
		t.Errorf("admin failure: %q", rec.Header().Get("Location"))
	}
}

func TestSSODisabled(t *testing.T) {
	h, _ := newAuthServer(t)
	rec := serve(h, httptest.NewRequest("GET", "/sso?token=x", nil))
	// without SSO the path is just a client route
	if rec.Code != http.StatusOK || rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
}
