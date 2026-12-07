// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
)

func newCredentialsServer(t *testing.T) (http.Handler, *fakeOpener) {
	t.Helper()
	h, fo := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeSocket
		o.Sockets = "/home/*/sockets/mysqld/mysqld.sock"
		o.Servers = nil
		o.SSO = auth.NewSSOVerifier(testSSOSecret)
		o.SSOMode = config.SSOCredentials
		o.SSOEnabled = true
	})
	fo.users["root"] = "pa'ss"
	return h, fo
}

func credToken(t *testing.T, server, password, db string) string {
	t.Helper()
	nonceSeq++
	tok, err := auth.SealSSO(testSSOSecret, auth.CredentialClaims{
		Server: server, User: "root", Password: password, Database: db,
		Expires: time.Now().Add(30 * time.Second).Unix(), Nonce: "nonce-0123456789-" + string(rune('a'+nonceSeq)), Theme: "dark",
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestSSOCredentialsSocket(t *testing.T) {
	h, fo := newCredentialsServer(t)
	rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(credToken(t, "alice", "pa'ss", "alice_shop")), nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/db/alice_shop" {
		t.Fatalf("redirect %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	if len(fo.targets) != 1 || fo.targets[0].Socket != "/home/alice/sockets/mysqld/mysqld.sock" {
		t.Errorf("targets %+v", fo.targets)
	}
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatal("no session")
	}
	r := httptest.NewRequest("GET", "/api/session", nil)
	r.AddCookie(session)
	if rec := serve(h, r); rec.Code != 200 {
		t.Errorf("session %d %s", rec.Code, rec.Body)
	}
}

func TestSSOCredentialsRejected(t *testing.T) {
	h, fo := newCredentialsServer(t)
	for name, tok := range map[string]string{
		"path escape":  credToken(t, "../etc", "pa'ss", ""),
		"bad password": credToken(t, "alice", "wrong", ""),
		"forged":       "v2.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"old format":   ssoToken("alice_shop"),
	} {
		rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(tok), nil))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") == "/" || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %q", name, rec.Code, rec.Header().Get("Location"))
		}
	}
	for _, tg := range fo.targets {
		if tg.Socket != "/home/alice/sockets/mysqld/mysqld.sock" {
			t.Errorf("opened %+v", tg)
		}
	}
	// a token works once
	tok := credToken(t, "alice", "pa'ss", "")
	serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(tok), nil))
	if rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(tok), nil)); rec.Header().Get("Location") != "/?error=auth.sso_invalid" {
		t.Errorf("replay %q", rec.Header().Get("Location"))
	}
}

func TestSocketModeLogin(t *testing.T) {
	h, fo := newCredentialsServer(t)
	rec := serve(h, jsonReq("POST", "/api/login", `{"server":"alice","user":"root","password":"pa'ss"}`))
	if rec.Code != 200 || len(fo.targets) != 1 || fo.targets[0].Socket != "/home/alice/sockets/mysqld/mysqld.sock" {
		t.Fatalf("login %d %s %+v", rec.Code, rec.Body, fo.targets)
	}
	if rec := serve(h, jsonReq("POST", "/api/login", `{"server":"../x","user":"root","password":"pa'ss"}`)); rec.Code != 400 || errCode(t, rec) != "auth.unknown_server" {
		t.Errorf("escape %d %s", rec.Code, rec.Body)
	}
}

func TestSSOCredentialsSocketList(t *testing.T) {
	h, fo := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeSocket
		o.Sockets = "MySQL=/home/*/sockets/mysqld/mysqld.sock,PostgreSQL=/home/*/sockets/postgres/.s.PGSQL.5432"
		o.Servers = nil
		o.SSO = auth.NewSSOVerifier(testSSOSecret)
		o.SSOMode = config.SSOCredentials
		o.SSOEnabled = true
	})
	fo.users["root"] = "pa'ss"
	rec := serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(credToken(t, "PostgreSQL:alice", "pa'ss", "")), nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("redirect %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	if len(fo.targets) != 1 || fo.targets[0].Socket != "/home/alice/sockets/postgres/.s.PGSQL.5432" || fo.targets[0].Engine != config.EnginePostgres {
		t.Errorf("targets %+v", fo.targets)
	}
	rec = serve(h, httptest.NewRequest("GET", "/sso?token="+url.QueryEscape(credToken(t, "alice", "pa'ss", "")), nil))
	if len(rec.Result().Cookies()) != 0 {
		t.Errorf("a name without its socket's label signed in")
	}
}
