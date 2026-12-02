// SPDX-License-Identifier: GPL-3.0-or-later

package dbx

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stefanpejcic/gavran/internal/config"
)

// itTargets reads GAVRAN_IT_SERVERS, a comma list of host:port from the e2e stack; without it the tests skip.
func itTargets(t *testing.T) []Target {
	t.Helper()
	v := os.Getenv("GAVRAN_IT_SERVERS")
	if v == "" {
		t.Skip("GAVRAN_IT_SERVERS not set")
	}
	var out []Target
	for _, a := range strings.Split(v, ",") {
		h, p, err := net.SplitHostPort(strings.TrimSpace(a))
		if err != nil {
			t.Fatal(err)
		}
		port, _ := strconv.Atoi(p)
		out = append(out, Target{Host: h, Port: port})
	}
	return out
}

func itPassword() string {
	if p := os.Getenv("E2E_PASSWORD"); p != "" {
		return p
	}
	return "user-e2e-only"
}

func TestIntegrationOpen(t *testing.T) {
	for _, target := range itTargets(t) {
		t.Run(target.Addr(), func(t *testing.T) {
			ctx := context.Background()
			c := &Connector{TLS: config.TLSNone}
			db, err := c.Open(ctx, target, "alice", itPassword())
			if err != nil {
				t.Fatal(err)
			}
			var v string
			if err := db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&v); err != nil || v == "" {
				t.Fatalf("version %q %v", v, err)
			}
			var cs string
			if err := db.QueryRowContext(ctx, "SELECT @@character_set_client").Scan(&cs); err != nil || cs != "utf8mb4" {
				t.Errorf("charset %q %v", cs, err)
			}
			_ = db.Close()

			if _, err := c.Open(ctx, target, "alice", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
				t.Errorf("wrong password: %v", err)
			}
			if _, err := c.Open(ctx, target, "nobody", "x"); !errors.Is(err, ErrInvalidCredentials) {
				t.Errorf("unknown user: %v", err)
			}

			// test servers have no certificate we trust, so required must refuse rather than skip checks
			req := &Connector{TLS: config.TLSRequired}
			if _, err := req.Open(ctx, target, "alice", itPassword()); !errors.Is(err, ErrTLS) {
				t.Errorf("required TLS: %v", err)
			}

			guarded := &Connector{TLS: config.TLSNone, Guard: true}
			if _, err := guarded.Open(ctx, target, "alice", itPassword()); !errors.Is(err, ErrBlockedAddress) {
				t.Errorf("guard: %v", err)
			}
			guarded.AllowPrivate = true
			if db, err := guarded.Open(ctx, target, "alice", itPassword()); err != nil {
				t.Errorf("guard with private allowed: %v", err)
			} else {
				_ = db.Close()
			}
		})
	}
}
