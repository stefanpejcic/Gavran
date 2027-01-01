// SPDX-License-Identifier: GPL-3.0-or-later

// Package httpapi wires the HTTP routes, JSON API and static frontend.
package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"io/fs"
	"mime"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"time"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
)

// Options configures the HTTP handler.
type Options struct {
	Version string
	Static  fs.FS
	HTTPS   bool

	Codec   *auth.Codec
	Opener  Opener
	Pool    *dbx.Pool
	Mode    config.Mode
	Servers []config.Server
	// Engine is the engine of fixed, any and socket modes; list servers carry their own
	Engine     config.Engine
	SSOEnabled bool
	SSO        *auth.SSOVerifier
	TempUsers  TempUserStore
	// SSOMode picks temporary users or credentials sent by the host app
	SSOMode config.SSOMode
	// Sockets is the socket path pattern of socket mode
	Sockets    string
	SessionTTL time.Duration
	// QueryTimeout caps every statement run for a user; MaxRows caps a page
	QueryTimeout time.Duration
	MaxRows      int
	// ImportMaxSize caps an upload in bytes
	ImportMaxSize int64
	TrustProxy    []netip.Prefix
	// EmbedSecret admits a panel that proxies requests over loopback with the user's login
	EmbedSecret string
	// EmbedFrom are panel addresses besides loopback allowed to send embedded requests
	EmbedFrom []netip.Prefix
	// Brand is the admin's own name, logo and accent colour
	Brand config.Brand
}

const appCSP = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

// New returns the root handler.
func New(o Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": o.Version})
	})
	brandRoutes(mux, o.Brand)
	if o.Codec != nil {
		a := newAuthAPI(o)
		mux.HandleFunc("GET /api/config", a.config)
		mux.HandleFunc("POST /api/login", a.login)
		mux.HandleFunc("GET /api/session", a.withSession(a.session))
		mux.HandleFunc("POST /api/logout", a.withSession(a.logout))
		(&dataAPI{authAPI: a}).routes(mux)
		if o.SSO != nil && (o.TempUsers != nil || o.SSOMode == config.SSOCredentials) {
			mux.HandleFunc("GET /sso", a.sso)
		}
	}
	mux.Handle("/", fallback(spa(o.Static)))
	return securityHeaders(o.HTTPS, embedMiddleware(o, http.NewCrossOriginProtection().Handler(schemaPaths(mux))))
}

func securityHeaders(https bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", appCSP)
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// fallback handles everything no explicit route matched.
func fallback(spa http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			writeError(w, http.StatusNotFound, "api.not_found")
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		default:
			spa.ServeHTTP(w, r)
		}
	})
}

// spa serves built assets and falls back to index.html for client-side routes.
func spa(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "index.html" {
			serveIndex(w, r, static)
			return
		}
		if _, err := fs.Stat(static, name); err == nil {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			if precompressed(w, r, static, name) {
				return
			}
			files.ServeHTTP(w, r)
			return
		} else if !errors.Is(err, fs.ErrNotExist) || path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, r, static)
	})
}

// serveIndex roots the build's relative asset links ("./assets/...") at the base path, since routes like /db/x sit deeper.
func serveIndex(w http.ResponseWriter, r *http.Request, static fs.FS) {
	b, err := fs.ReadFile(static, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	base := html.EscapeString(basePath(r))
	b = bytes.ReplaceAll(b, []byte(`="./`), []byte(`="`+base+`/`))
	if base != "" {
		b = bytes.Replace(b, []byte("<head>"), []byte(`<head><meta name="gavran-base" content="`+base+`">`), 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b) //nolint:gosec // our own build output; the base path is a checked path, escaped above
}

// precompressed serves name.br or name.gz from the embedded build when the browser accepts it.
func precompressed(w http.ResponseWriter, r *http.Request, static fs.FS, name string) bool {
	accept := r.Header.Get("Accept-Encoding")
	for _, enc := range []struct{ token, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
		if !strings.Contains(accept, enc.token) {
			continue
		}
		b, err := fs.ReadFile(static, name+enc.ext)
		if err != nil {
			continue
		}
		h := w.Header()
		ct := mime.TypeByExtension(path.Ext(name))
		if ct == "" {
			ct = "application/octet-stream"
		}
		h.Set("Content-Type", ct)
		h.Set("Content-Encoding", enc.token)
		h.Add("Vary", "Accept-Encoding")
		_, _ = w.Write(b) //nolint:gosec // our own embedded build output
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError sends a stable error code that the client translates.
func writeError(w http.ResponseWriter, code int, errCode string) {
	writeJSON(w, code, map[string]string{"error": errCode})
}
