// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"net/http"

	"github.com/stefanpejcic/gavran/internal/config"
)

// brandRoutes serves the admin's name, accent colour and logos, which the login page needs before anyone signs in.
func brandRoutes(mux *http.ServeMux, b config.Brand) {
	name := b.Name
	if name == "" {
		name = "Gavran"
	}
	mux.HandleFunc("GET /api/brand", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{
			"name": name, "accent": b.Accent, "logo": len(b.Logo.Data) > 0, "logoDark": len(b.LogoDark.Data) > 0,
		})
	})
	mux.HandleFunc("GET /brand/logo", serveLogo(b.Logo))
	mux.HandleFunc("GET /brand/logo-dark", serveLogo(b.LogoDark))
	// the tab icon has its address in the built page
	if len(b.Icon.Data) > 0 {
		mux.HandleFunc("GET /favicon.svg", serveLogo(b.Icon))
		mux.HandleFunc("GET /favicon.ico", serveLogo(b.Icon))
	}
}

func serveLogo(l config.Logo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(l.Data) == 0 {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", l.Type)
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		h.Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(l.Data) //nolint:gosec // admin-supplied file, served with a sandbox CSP and shown only through <img>
	}
}
