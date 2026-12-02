// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
)

// SessionCookie holds the sealed session; CSRFHeader must echo the session's token on every change.
const (
	SessionCookie = "gavran_session"
	CSRFHeader    = "X-CSRF-Token"
)

// Opener connects as a MySQL user, failing on bad credentials.
type Opener interface {
	Open(ctx context.Context, t dbx.Target, user, password string) (*sql.DB, error)
}

type authAPI struct {
	o       Options
	limiter *failLimiter
	now     func() time.Time
}

func newAuthAPI(o Options) *authAPI {
	return &authAPI{o: o, limiter: newFailLimiter(), now: time.Now}
}

type sessionView struct {
	User   string `json:"user"`
	Server string `json:"server"`
	CSRF   string `json:"csrf"`
}

func view(s auth.Session) sessionView {
	return sessionView{User: s.User, Server: s.Server, CSRF: s.CSRF}
}

func (a *authAPI) config(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	servers := []string{}
	if a.o.Mode == config.ModeList {
		for _, s := range a.o.Servers {
			servers = append(servers, s.Name)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": a.o.Mode, "servers": servers, "sso": a.o.SSOEnabled})
}

// current returns the session from the request cookie, if valid.
func (a *authAPI) current(r *http.Request) (auth.Session, bool) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return auth.Session{}, false
	}
	s, err := a.o.Codec.Decode(c.Value, a.now())
	return s, err == nil
}

// withSession runs next only for a valid session, and for changes only with the matching CSRF header.
func (a *authAPI) withSession(next func(http.ResponseWriter, *http.Request, auth.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		s, ok := a.current(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "auth.required")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead &&
			subtle.ConstantTimeCompare([]byte(r.Header.Get(CSRFHeader)), []byte(s.CSRF)) != 1 {
			writeError(w, http.StatusForbidden, "auth.csrf")
			return
		}
		next(w, r, s)
	}
}

func (a *authAPI) session(w http.ResponseWriter, _ *http.Request, s auth.Session) {
	writeJSON(w, http.StatusOK, view(s))
}

type loginRequest struct {
	Server   string `json:"server"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "request.unsupported_media_type")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return false
	}
	return true
}

// resolveServer turns the login form into a session server name and a target, never trusting a host outside any mode.
func (a *authAPI) resolveServer(req loginRequest) (string, dbx.Target, string) {
	switch a.o.Mode {
	case config.ModeAny:
		host := strings.TrimSpace(req.Host)
		port := req.Port
		if port == 0 {
			port = config.DefaultPort
		}
		if !validHost(host) || port < 1 || port > 65535 {
			return "", dbx.Target{}, "auth.invalid_host"
		}
		t := dbx.Target{Host: host, Port: port}
		return t.Addr(), t, ""
	case config.ModeList:
		for _, s := range a.o.Servers {
			if s.Name == req.Server {
				return s.Name, dbx.Target{Host: s.Host, Port: s.Port}, ""
			}
		}
		return "", dbx.Target{}, "auth.unknown_server"
	default:
		s := a.o.Servers[0]
		return s.Name, dbx.Target{Host: s.Host, Port: s.Port}, ""
	}
}

func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return a.Zone() == ""
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

func (a *authAPI) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.User == "" || len(req.User) > 255 || len(req.Password) > 1024 {
		writeError(w, http.StatusBadRequest, "request.invalid")
		return
	}
	name, target, bad := a.resolveServer(req)
	if bad != "" {
		writeError(w, http.StatusBadRequest, bad)
		return
	}
	ip := clientIP(r, a.o.TrustProxy)
	userKey := "u:" + req.User + "@" + name
	if a.limiter.blocked(ip) || a.limiter.blocked(userKey) {
		writeError(w, http.StatusTooManyRequests, "auth.rate_limited")
		return
	}

	key := dbx.Key(name, req.User, req.Password)
	// a fresh connect proves the password still works, even if an older pool exists
	a.o.Pool.Drop(key)
	_, err := a.o.Pool.Get(r.Context(), key, func(ctx context.Context) (*sql.DB, error) {
		return a.o.Opener.Open(ctx, target, req.User, req.Password)
	})
	if err != nil {
		if errors.Is(err, dbx.ErrInvalidCredentials) {
			a.limiter.fail(ip)
			a.limiter.fail(userKey)
			slog.Info("login failed", "ip", ip, "server", name)
		}
		writeDBError(w, err)
		return
	}

	s := auth.Session{Server: name, User: req.User, Password: req.Password, CSRF: auth.RandomToken()}
	if !a.issue(w, r, &s) {
		return
	}
	slog.Info("login", "ip", ip, "server", name)
	writeJSON(w, http.StatusOK, view(s))
}

func (a *authAPI) logout(w http.ResponseWriter, r *http.Request, s auth.Session) {
	a.o.Pool.Drop(dbx.Key(s.Server, s.User, s.Password))
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows the request scheme so plain-HTTP setups behind a proxy still work
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r, a.o.HTTPS, a.o.TrustProxy),
	})
	w.WriteHeader(http.StatusNoContent)
}

// issue sets the session cookie; it writes an error response on failure.
func (a *authAPI) issue(w http.ResponseWriter, r *http.Request, s *auth.Session) bool {
	if s.Expires == 0 {
		s.Expires = a.now().Add(a.o.SessionTTL).Unix()
	}
	v, err := a.o.Codec.Encode(*s)
	if err != nil {
		slog.Error("session encode", "err", err)
		writeError(w, http.StatusInternalServerError, "server.error")
		return false
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows the request scheme
		Name: SessionCookie, Value: v, Path: "/", Expires: time.Unix(s.Expires, 0),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r, a.o.HTTPS, a.o.TrustProxy),
	})
	return true
}

// writeDBError turns a connection or query error into a stable code; MySQL errors keep their number and text.
func writeDBError(w http.ResponseWriter, err error) {
	var me *mysql.MySQLError
	switch {
	case errors.Is(err, dbx.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "auth.invalid_credentials")
	case errors.Is(err, dbx.ErrBlockedAddress):
		writeError(w, http.StatusBadRequest, "db.address_blocked")
	case errors.Is(err, dbx.ErrTLS):
		slog.Warn("database tls failed", "err", err)
		writeError(w, http.StatusBadGateway, "db.tls_failed")
	case errors.As(err, &me):
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "db.error", "number": me.Number, "message": me.Message})
	default:
		slog.Warn("database unreachable", "err", err)
		writeError(w, http.StatusBadGateway, "db.unreachable")
	}
}
