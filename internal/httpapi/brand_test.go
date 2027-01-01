// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stefanpejcic/gavran/internal/config"
)

func TestBrand(t *testing.T) {
	svg := func(s string) config.Logo { return config.Logo{Data: []byte(s), Type: "image/svg+xml"} }
	h := New(Options{Static: testFS, Brand: config.Brand{Name: "Host DB", Accent: "#ff6600", Logo: svg("<svg/>"), LogoDark: svg("<svg id='d'/>")}})
	var b struct {
		Name, Accent   string
		Logo, LogoDark bool
	}
	rec := do(h, http.MethodGet, "/api/brand")
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	if rec.Code != 200 || b.Name != "Host DB" || b.Accent != "#ff6600" || !b.Logo || !b.LogoDark {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for path, want := range map[string]string{"/brand/logo": "<svg/>", "/brand/logo-dark": "<svg id='d'/>"} {
		rec = do(h, http.MethodGet, path)
		if rec.Code != 200 || rec.Body.String() != want || rec.Header().Get("Content-Type") != "image/svg+xml" ||
			!strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("%s: %d %v %s", path, rec.Code, rec.Header(), rec.Body)
		}
	}
	plain := New(Options{Static: testFS})
	_ = json.Unmarshal(do(plain, http.MethodGet, "/api/brand").Body.Bytes(), &b)
	if b.Name != "Gavran" || b.Accent != "" || b.Logo || b.LogoDark {
		t.Fatalf("default brand %+v", b)
	}
	if rec := do(plain, http.MethodGet, "/brand/logo"); rec.Code != 404 {
		t.Fatalf("no logo: %d", rec.Code)
	}
}
