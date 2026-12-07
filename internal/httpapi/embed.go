// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"unicode"

	"github.com/stefanpejcic/gavran/internal/auth"
	"github.com/stefanpejcic/gavran/internal/config"
)

// Embedded mode: a panel proxies each request over loopback with the secret and the user's database login,
// so the panel's session is Gavran's and Gavran keeps none of its own.
const (
	hdrEmbedSecret   = "X-Gavran-Embed-Secret" //nolint:gosec // a header name, not a credential
	hdrEmbedServer   = "X-Gavran-Embed-Server"
	hdrEmbedUser     = "X-Gavran-Embed-User"
	hdrEmbedPassword = "X-Gavran-Embed-Password" //nolint:gosec // a header name; the value is base64 so any password survives a header
	hdrEmbedDatabase = "X-Gavran-Embed-Database" // the PostgreSQL database to connect to first
	hdrEmbedBase     = "X-Gavran-Embed-Base"     // the path Gavran is served under, like /panel/gavran/index.php
	hdrEmbedExit     = "X-Gavran-Embed-Exit"     // where leaving Gavran leads, a path on the panel
)

type embedInfo struct {
	base, exit string
	session    auth.Session
}

type embedKey struct{}

func embedFrom(r *http.Request) *embedInfo {
	e, _ := r.Context().Value(embedKey{}).(*embedInfo)
	return e
}

// basePath is the prefix of every link Gavran writes into its page: "" unless embedded.
func basePath(r *http.Request) string {
	if e := embedFrom(r); e != nil {
		return e.base
	}
	return ""
}

var embedPathRe = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+/?$`)

// embedMiddleware admits panel requests only from loopback with the secret; requests without the header pass through.
func embedMiddleware(o Options, next http.Handler) http.Handler {
	if o.EmbedSecret == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(hdrEmbedSecret)
		if got == "" {
			next.ServeHTTP(w, r)
			return
		}
		peer, ok := peerAddr(r)
		if !ok || !embedPeer(o, peer) || subtle.ConstantTimeCompare([]byte(got), []byte(o.EmbedSecret)) != 1 {
			slog.Warn("embedded request refused", "ip", r.RemoteAddr)
			writeError(w, http.StatusForbidden, "auth.required")
			return
		}
		e, ok := parseEmbed(o, r)
		if !ok {
			writeError(w, http.StatusBadRequest, "request.invalid")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), embedKey{}, e)))
	})
}

// embedPeer admits loopback, and the panel addresses the admin listed for a panel in another container.
func embedPeer(o Options, peer netip.Addr) bool {
	if peer.IsLoopback() {
		return true
	}
	for _, p := range o.EmbedFrom {
		if p.Contains(peer.Unmap()) {
			return true
		}
	}
	return false
}

func parseEmbed(o Options, r *http.Request) (*embedInfo, bool) {
	server := r.Header.Get(hdrEmbedServer)
	user := r.Header.Get(hdrEmbedUser)
	pass, err := base64.StdEncoding.DecodeString(r.Header.Get(hdrEmbedPassword))
	database := r.Header.Get(hdrEmbedDatabase)
	base := strings.TrimSuffix(r.Header.Get(hdrEmbedBase), "/")
	exit := r.Header.Get(hdrEmbedExit)
	if err != nil || len(pass) == 0 || len(pass) > 1024 || !printable(user, 128) || user == "" || !printable(database, 128) ||
		!embedPathRe.MatchString(base) || exit != "" && !embedPathRe.MatchString(exit) || strings.Contains(base+exit, "/../") {
		return nil, false
	}
	switch o.Mode {
	case config.ModeList:
		known := false
		for _, s := range o.Servers {
			known = known || s.Name == server
		}
		if !known {
			return nil, false
		}
	case config.ModeSocket:
		if _, _, ok := config.SocketTarget(o.Sockets, o.Engine, server); !ok {
			return nil, false
		}
	case config.ModeFixed:
		server = o.Servers[0].Name
	default:
		return nil, false
	}
	s := auth.Session{Server: server, User: user, Password: string(pass), Database: database}
	// stable for the login, so the page reads it once from /api/session; the panel's own URL token guards it too
	mac := hmac.New(sha256.New, []byte(o.EmbedSecret))
	mac.Write([]byte(server + "\x00" + user + "\x00" + string(pass)))
	s.CSRF = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return &embedInfo{base: base, exit: exit, session: s}, true
}

func printable(s string, limit int) bool {
	if len(s) > limit {
		return false
	}
	for _, c := range s {
		if !unicode.IsPrint(c) {
			return false
		}
	}
	return true
}
