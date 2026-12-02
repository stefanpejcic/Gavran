// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var testFS = fstest.MapFS{
	"index.html":    {Data: []byte("<!doctype html><title>gavran</title>")},
	"assets/app.js": {Data: []byte("console.log(1)")},
}

func do(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	h := New(Options{Version: "1.2.3", Static: testFS})
	rec := do(h, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type = %q", ct)
	}
	var body struct{ Status, Version string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.Version != "1.2.3" {
		t.Errorf("body = %+v", body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("healthz must not be cached")
	}
}

func TestHealthzMethod(t *testing.T) {
	h := New(Options{Static: testFS})
	if rec := do(h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("code = %d", rec.Code)
	}
}

func TestStatic(t *testing.T) {
	h := New(Options{Static: testFS})
	rec := do(h, http.MethodGet, "/assets/app.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Errorf("asset: %d %q", rec.Code, rec.Body.String())
	}
	rec = do(h, http.MethodGet, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "gavran") {
		t.Errorf("index: %d %q", rec.Code, rec.Body.String())
	}
}

func TestSPAFallback(t *testing.T) {
	h := New(Options{Static: testFS})
	rec := do(h, http.MethodGet, "/db/shop/table/orders")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "gavran") {
		t.Errorf("fallback: %d %q", rec.Code, rec.Body.String())
	}
	if rec := do(h, http.MethodGet, "/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset code = %d", rec.Code)
	}
}

func TestUnknownAPI(t *testing.T) {
	h := New(Options{Static: testFS})
	rec := do(h, http.MethodGet, "/api/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d", rec.Code)
	}
	var body struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "api.not_found" {
		t.Errorf("error = %q", body.Error)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := New(Options{Static: testFS})
	rec := do(h, http.MethodGet, "/")
	for k, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"X-Frame-Options":        "DENY",
		"X-Robots-Tag":           "noindex, nofollow, noarchive",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q", k, got)
		}
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing CSP")
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must not be sent over plain HTTP")
	}
}

func TestHSTS(t *testing.T) {
	h := New(Options{Static: testFS, HTTPS: true})
	rec := do(h, http.MethodGet, "/healthz")
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("HSTS = %q", got)
	}
}

func TestStaticPrecompressed(t *testing.T) {
	static := fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html>")},
		"assets/app.js":    {Data: []byte("console.log('plain')")},
		"assets/app.js.br": {Data: []byte("BROTLI")},
		"assets/app.js.gz": {Data: []byte("GZIP")},
	}
	h := New(Options{Static: static})
	get := func(enc string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/assets/app.js", nil)
		if enc != "" {
			r.Header.Set("Accept-Encoding", enc)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := get("gzip, deflate, br")
	if rec.Body.String() != "BROTLI" || rec.Header().Get("Content-Encoding") != "br" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("br: %q %v", rec.Body.String(), rec.Header())
	}
	if rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Error("missing Vary")
	}
	if rec = get("gzip"); rec.Body.String() != "GZIP" || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("gz: %q %v", rec.Body.String(), rec.Header())
	}
	if rec = get(""); rec.Body.String() != "console.log('plain')" || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("identity: %q %v", rec.Body.String(), rec.Header())
	}
}
