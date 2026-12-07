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
	"net/url"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"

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

// TempUserStore creates and drops the temporary users behind SSO sessions.
type TempUserStore interface {
	Create(ctx context.Context, dbs []string, exp time.Time) (user, password string, err error)
	Drop(ctx context.Context, user string) error
}

// Pref cookies are read by the pre-paint script and hold no secrets.
const (
	langCookie       = "gavran_lang"
	themeCookie      = "gavran_theme"
	prefCookieMaxAge = 365 * 24 * 3600
)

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
	// Temp marks a temporary SSO account, which has no password of its own to change
	Temp bool `json:"temp,omitempty"`
	// Embedded marks a session a panel hands over on every request; Exit is where leaving leads
	Embedded bool   `json:"embedded,omitempty"`
	Exit     string `json:"exit,omitempty"`
}

func view(s auth.Session) sessionView {
	return sessionView{User: s.User, Server: s.Server, CSRF: s.CSRF, Temp: s.Temp}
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
	if e := embedFrom(r); e != nil {
		return e.session, true
	}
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

func (a *authAPI) session(w http.ResponseWriter, r *http.Request, s auth.Session) {
	v := view(s)
	if e := embedFrom(r); e != nil {
		v.Embedded, v.Exit = true, e.exit
	}
	writeJSON(w, http.StatusOK, v)
}

type loginRequest struct {
	Server   string `json:"server"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJSONLimit(w, r, v, 64<<10)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "request.unsupported_media_type")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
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
			port = a.o.Engine.Port()
		}
		if !validHost(host) || port < 1 || port > 65535 {
			return "", dbx.Target{}, "auth.invalid_host"
		}
		t := dbx.Target{Host: host, Port: port, Engine: a.o.Engine}
		return t.Addr(), t, ""
	case config.ModeSocket:
		name := strings.TrimSpace(req.Server)
		path, engine, ok := config.SocketTarget(a.o.Sockets, a.o.Engine, name)
		if !ok {
			return "", dbx.Target{}, "auth.unknown_server"
		}
		return name, dbx.Target{Socket: path, Engine: engine}, ""
	case config.ModeList:
		for _, s := range a.o.Servers {
			if s.Name == req.Server {
				return s.Name, dbx.Target{Host: s.Host, Port: s.Port, Engine: s.Engine, Source: s.Source}, ""
			}
		}
		return "", dbx.Target{}, "auth.unknown_server"
	default:
		s := a.o.Servers[0]
		return s.Name, dbx.Target{Host: s.Host, Port: s.Port, Engine: s.Engine, Source: s.Source}, ""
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
			if !isHostChar(c) {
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
	if e := embedFrom(r); e != nil {
		// the panel owns the login: leaving Gavran goes back to it
		writeJSON(w, http.StatusOK, map[string]string{"exit": e.exit})
		return
	}
	if s.Temp && a.o.TempUsers != nil {
		// a failed drop is not fatal: the sweep removes the user once it expires
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
		if err := a.o.TempUsers.Drop(ctx, s.User); err != nil {
			slog.Warn("dropping temporary user failed", "err", err)
		}
		cancel()
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows the request scheme so plain-HTTP setups behind a proxy still work
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r, a.o.HTTPS, a.o.TrustProxy),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *authAPI) sso(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.o.SSOMode == config.SSOCredentials {
		a.ssoCredentials(w, r)
		return
	}
	fail := func(code string) {
		http.Redirect(w, r, "/?error="+code, http.StatusSeeOther)
	}
	ip := clientIP(r, a.o.TrustProxy)
	claims, err := a.o.SSO.Verify(r.URL.Query().Get("token"))
	if err != nil {
		slog.Info("sso token rejected", "err", err, "ip", ip)
		fail("auth.sso_invalid")
		return
	}
	srv := a.o.Servers[0]
	exp := a.now().Add(a.o.SessionTTL)
	user, password, err := a.o.TempUsers.Create(r.Context(), claims.Databases, exp)
	if err != nil {
		slog.Error("sso temporary user failed", "err", err, "sso_user", claims.User)
		if errors.Is(err, auth.ErrSSOScope) {
			fail("auth.sso_scope")
			return
		}
		fail("auth.sso_failed")
		return
	}
	target := dbx.Target{Host: srv.Host, Port: srv.Port, Engine: srv.Engine, Source: srv.Source}
	if _, err := a.o.Pool.Get(r.Context(), dbx.Key(srv.Name, user, password), func(ctx context.Context) (*sql.DB, error) {
		return a.o.Opener.Open(ctx, target, user, password)
	}); err != nil {
		slog.Error("sso temporary user cannot log in", "err", err, "sso_user", claims.User)
		_ = a.o.TempUsers.Drop(context.WithoutCancel(r.Context()), user)
		fail("auth.sso_failed")
		return
	}
	s := auth.Session{Server: srv.Name, User: user, Password: password, Temp: true, CSRF: auth.RandomToken(), Expires: exp.Unix()}
	if !a.issue(w, r, &s) {
		return
	}
	a.setPrefs(w, r, claims.Lang, claims.Theme)
	slog.Info("sso login", "ip", ip, "sso_user", claims.User, "databases", len(claims.Databases))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ssoCredentials logs in with a MySQL account the host app sent encrypted; the server it names must be one this mode allows.
func (a *authAPI) ssoCredentials(w http.ResponseWriter, r *http.Request) {
	fail := func(code string) {
		http.Redirect(w, r, "/?error="+code, http.StatusSeeOther)
	}
	ip := clientIP(r, a.o.TrustProxy)
	c, err := a.o.SSO.VerifyCredentials(r.URL.Query().Get("token"))
	if err != nil {
		slog.Info("sso token rejected", "err", err, "ip", ip)
		fail("auth.sso_invalid")
		return
	}
	name, target, bad := a.resolveServer(loginRequest{Server: c.Server})
	if bad != "" {
		slog.Info("sso token names an unknown server", "ip", ip)
		fail("auth.sso_invalid")
		return
	}
	key := dbx.Key(name, c.User, c.Password)
	a.o.Pool.Drop(key)
	if _, err := a.o.Pool.Get(r.Context(), key, func(ctx context.Context) (*sql.DB, error) {
		return a.o.Opener.Open(ctx, target, c.User, c.Password)
	}); err != nil {
		slog.Warn("sso login failed", "err", err, "ip", ip, "server", name)
		fail("auth.sso_failed")
		return
	}
	s := auth.Session{Server: name, User: c.User, Password: c.Password, CSRF: auth.RandomToken()}
	if !a.issue(w, r, &s) {
		return
	}
	a.setPrefs(w, r, c.Lang, c.Theme)
	slog.Info("sso login", "ip", ip, "server", name)
	to := "/"
	if c.Database != "" {
		to = "/db/" + url.PathEscape(c.Database)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// setPrefs hands the host app's language and theme to the page, which reads them before first paint.
func (a *authAPI) setPrefs(w http.ResponseWriter, r *http.Request, lang, theme string) {
	secure := isSecure(r, a.o.HTTPS, a.o.TrustProxy)
	for name, val := range map[string]string{langCookie: lang, themeCookie: theme} {
		if val == "" {
			continue
		}
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // read by the pre-paint script, holds no secrets
			Name: name, Value: val, Path: "/", MaxAge: prefCookieMaxAge, SameSite: http.SameSiteLaxMode, Secure: secure,
		})
	}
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
	var pe *pgconn.PgError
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
	case errors.As(err, &pe):
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "db.error", "sqlstate": pe.Code, "message": pe.Message})
	default:
		slog.Warn("database unreachable", "err", err)
		writeError(w, http.StatusBadGateway, "db.unreachable")
	}
}

func isHostChar(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}
