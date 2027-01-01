// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stefanpejcic/gavran/internal/config"
)

func TestBrandIcon(t *testing.T) {
	get := func(h http.Handler, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	mux := http.NewServeMux()
	brandRoutes(mux, config.Brand{Icon: config.Logo{Data: []byte("icon"), Type: "image/png"}})
	for _, p := range []string{"/favicon.svg", "/favicon.ico"} {
		if rec := get(mux, p); rec.Body.String() != "icon" || rec.Header().Get("Content-Type") != "image/png" {
			t.Errorf("%s: %q %s", p, rec.Body, rec.Header().Get("Content-Type"))
		}
	}
	mux = http.NewServeMux()
	brandRoutes(mux, config.Brand{})
	if rec := get(mux, "/favicon.svg"); rec.Code != http.StatusNotFound {
		t.Errorf("without an icon the built one has to be served: %d", rec.Code)
	}
}
