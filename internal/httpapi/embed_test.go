// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stefanpejcic/gavran/internal/config"
)

const testEmbedSecret = "embed-secret-for-tests-only-0123456789"

func embedServer(t *testing.T) (http.Handler, *fakeOpener) {
	t.Helper()
	return newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeList
		o.Servers = []config.Server{
			{Name: "MySQL", Host: "127.0.0.1", Port: 3306},
			{Name: "PostgreSQL", Host: "127.0.0.200", Port: 5432, Engine: config.EnginePostgres},
		}
		o.EmbedSecret = testEmbedSecret
	})
}

// embedReq is what a panel's proxy sends: from loopback, with the secret and the user's login.
func embedReq(method, path, body string, hdr map[string]string) *http.Request {
	r := jsonReq(method, path, body)
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("X-Gavran-Embed-Secret", testEmbedSecret)
	r.Header.Set("X-Gavran-Embed-Server", "MySQL")
	r.Header.Set("X-Gavran-Embed-User", "alice")
	r.Header.Set("X-Gavran-Embed-Password", base64.StdEncoding.EncodeToString([]byte("secret")))
	r.Header.Set("X-Gavran-Embed-Base", "/cpsess123/3rdparty/gavran/index.php")
	r.Header.Set("X-Gavran-Embed-Exit", "/cpsess123/")
	for k, v := range hdr {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	return r
}

func TestEmbedSession(t *testing.T) {
	h, _ := embedServer(t)
	rec := serve(h, embedReq("GET", "/api/session", "", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("session %d %s", rec.Code, rec.Body)
	}
	var s struct {
		User, Server, CSRF, Exit string
		Embedded                 bool
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	if s.User != "alice" || s.Server != "MySQL" || s.CSRF == "" || !s.Embedded || s.Exit != "/cpsess123/" {
		t.Fatalf("session %+v", s)
	}
	if again := serve(h, embedReq("GET", "/api/session", "", nil)); !strings.Contains(again.Body.String(), s.CSRF) {
		t.Errorf("the token changed between requests")
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Errorf("an embedded session sets no cookie: %v", rec.Result().Cookies())
	}

	// changes still need the token, which the page reads from the session
	if rec := serve(h, embedReq("POST", "/api/logout", "", nil)); rec.Code != http.StatusForbidden {
		t.Errorf("change without token %d", rec.Code)
	}
	// signing out of an embedded session leaves the panel's login alone
	if rec := serve(h, embedReq("POST", "/api/logout", "", map[string]string{CSRFHeader: s.CSRF})); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"exit":"/cpsess123/"`) {
		t.Errorf("logout %d %s", rec.Code, rec.Body)
	}
}

func TestEmbedRefused(t *testing.T) {
	h, _ := embedServer(t)
	remote := embedReq("GET", "/api/session", "", nil)
	remote.RemoteAddr = "192.0.2.10:5000"
	cases := map[string]*http.Request{
		"not from loopback": remote,
		"wrong secret":      embedReq("GET", "/api/session", "", map[string]string{"X-Gavran-Embed-Secret": strings.Repeat("x", 40)}),
	}
	for name, r := range cases {
		if rec := serve(h, r); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	bad := map[string]map[string]string{
		"unknown server":  {"X-Gavran-Embed-Server": "Other"},
		"no user":         {"X-Gavran-Embed-User": ""},
		"password":        {"X-Gavran-Embed-Password": "%%%"},
		"base":            {"X-Gavran-Embed-Base": "/x/../y"},
		"base with quote": {"X-Gavran-Embed-Base": `/a"b`},
		"exit elsewhere":  {"X-Gavran-Embed-Exit": "https://evil.example/"},
		"database":        {"X-Gavran-Embed-Database": "a\x00b"},
	}
	for name, hdr := range bad {
		if rec := serve(h, embedReq("GET", "/api/session", "", hdr)); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	// without the secret header a request is an ordinary one
	if rec := serve(h, jsonReq("GET", "/api/session", "")); rec.Code != http.StatusUnauthorized {
		t.Errorf("plain request %d", rec.Code)
	}
}

func TestEmbedNeedsSecretConfigured(t *testing.T) {
	h, _ := newAuthServer(t)
	if rec := serve(h, embedReq("GET", "/api/session", "", map[string]string{"X-Gavran-Embed-Server": ""})); rec.Code != http.StatusUnauthorized {
		t.Errorf("embedding without GAVRAN_EMBED_SECRET %d", rec.Code)
	}
}

func TestEmbedConnects(t *testing.T) {
	h, fo := embedServer(t)
	fo.users["owner"] = "cpses_x_pw"
	r := embedReq("GET", "/api/databases", "", map[string]string{
		"X-Gavran-Embed-Server":   "PostgreSQL",
		"X-Gavran-Embed-User":     "owner",
		"X-Gavran-Embed-Password": base64.StdEncoding.EncodeToString([]byte("cpses_x_pw")),
		"X-Gavran-Embed-Database": "owner_shop",
	})
	serve(h, r)
	if len(fo.targets) == 0 {
		t.Fatal("never connected")
	}
	if got := fo.targets[0]; got.Host != "127.0.0.200" || got.Database != "owner_shop" {
		t.Errorf("target %+v", got)
	}
}

func TestEmbedIndex(t *testing.T) {
	h, _ := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeList
		o.Servers = []config.Server{{Name: "MySQL", Host: "127.0.0.1", Port: 3306}}
		o.EmbedSecret = testEmbedSecret
		o.Static = mapFS(`<!doctype html><html><head><script type="module" src="./assets/app.js"></script></head></html>`)
	})
	body := serve(h, embedReq("GET", "/db/shop", "", nil)).Body.String()
	if !strings.Contains(body, `<meta name="gavran-base" content="/cpsess123/3rdparty/gavran/index.php">`) ||
		!strings.Contains(body, `src="/cpsess123/3rdparty/gavran/index.php/assets/app.js"`) {
		t.Errorf("index %s", body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if b := rec.Body.String(); !strings.Contains(b, `src="/assets/app.js"`) || strings.Contains(b, "gavran-base") {
		t.Errorf("standalone index %s", b)
	}
}

func mapFS(index string) fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte(index)}, "assets/app.js": {Data: []byte("1")}}
}

func TestEmbedFromPanelAddress(t *testing.T) {
	h, _ := newAuthServer(t, func(o *Options) {
		o.Mode = config.ModeList
		o.Servers = []config.Server{{Name: "MySQL", Host: "127.0.0.1", Port: 3306}}
		o.EmbedSecret = testEmbedSecret
		o.EmbedFrom = []netip.Prefix{netip.MustParsePrefix("172.20.0.5/32")}
	})
	panel := embedReq("GET", "/api/session", "", nil)
	panel.RemoteAddr = "172.20.0.5:41000"
	if rec := serve(h, panel); rec.Code != http.StatusOK {
		t.Errorf("panel address: %d %s", rec.Code, rec.Body)
	}
	other := embedReq("GET", "/api/session", "", nil)
	other.RemoteAddr = "172.20.0.9:41000"
	if rec := serve(h, other); rec.Code != http.StatusForbidden {
		t.Errorf("other address: %d", rec.Code)
	}
}
