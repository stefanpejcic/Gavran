// SPDX-License-Identifier: GPL-3.0-or-later

package dbx

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/config"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		in   error
		want error
	}{
		{&mysql.MySQLError{Number: 1045, Message: "Access denied"}, ErrInvalidCredentials},
		{&mysql.MySQLError{Number: 1698, Message: "Access denied"}, ErrInvalidCredentials},
		{&mysql.MySQLError{Number: 1040, Message: "Too many connections"}, nil},
		{fmt.Errorf("x: %w", ErrBlockedAddress), ErrBlockedAddress},
		{mysql.ErrNoTLS, ErrTLS},
		{&tls.CertificateVerificationError{Err: errors.New("bad")}, ErrTLS},
		{&net.OpError{Op: "dial", Err: errors.New("refused")}, ErrUnreachable},
	}
	for _, tc := range cases {
		got := classify(tc.in)
		if tc.want == nil {
			var me *mysql.MySQLError
			if !errors.As(got, &me) {
				t.Errorf("%v: got %v, want the MySQL error kept", tc.in, got)
			}
			continue
		}
		if !errors.Is(got, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestDriverConfig(t *testing.T) {
	c := &Connector{TLS: config.TLSPreferred}
	cfg := c.driverConfig(Target{Host: "db.example.com", Port: 3307}, "alice", "pw")
	if cfg.Addr != "db.example.com:3307" || cfg.User != "alice" || cfg.Passwd != "pw" || cfg.Net != "tcp" {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.TLS == nil || cfg.TLS.InsecureSkipVerify || cfg.TLS.ServerName != "db.example.com" || !cfg.AllowFallbackToPlaintext {
		t.Errorf("preferred TLS = %+v fallback %v", cfg.TLS, cfg.AllowFallbackToPlaintext)
	}
	if cfg.MultiStatements || cfg.InterpolateParams || cfg.ParseTime || cfg.AllowCleartextPasswords || cfg.AllowAllFiles {
		t.Error("unsafe or lossy driver option enabled")
	}
	if cfg.DialFunc != nil {
		t.Error("admin-configured servers need no guard")
	}

	c = &Connector{TLS: config.TLSRequired, Guard: true}
	cfg = c.driverConfig(Target{Host: "db.example.com", Port: 3306}, "a", "b")
	if cfg.TLS == nil || cfg.AllowFallbackToPlaintext || cfg.DialFunc == nil {
		t.Errorf("required TLS = %+v fallback %v dial %v", cfg.TLS, cfg.AllowFallbackToPlaintext, cfg.DialFunc != nil)
	}

	c = &Connector{TLS: config.TLSNone}
	if cfg = c.driverConfig(Target{Host: "10.0.0.1", Port: 3306}, "a", "b"); cfg.TLS != nil {
		t.Error("none must not use TLS")
	}

	c = &Connector{TLS: config.TLSRequired, Guard: true}
	cfg = c.driverConfig(Target{Socket: "/home/a/mysqld.sock"}, "root", "pw")
	if cfg.Net != "unix" || cfg.Addr != "/home/a/mysqld.sock" || cfg.TLS != nil || cfg.DialFunc != nil {
		t.Errorf("socket cfg = %+v", cfg)
	}
}

func TestPostgresSocket(t *testing.T) {
	c := &Connector{TLS: config.TLSRequired}
	cfg, err := c.postgresConfig(Target{Socket: "/home/alice/run/.s.PGSQL.5433", Engine: config.EnginePostgres, Database: "shop"}, "alice", "pw")
	if err != nil {
		t.Fatal(err)
	}
	// a socket stays on the host: no TLS, and the folder and port come from the file name
	if cfg.Host != "/home/alice/run" || cfg.Port != 5433 || cfg.TLSConfig != nil || cfg.Database != "shop" {
		t.Errorf("config %s %d %v %s", cfg.Host, cfg.Port, cfg.TLSConfig, cfg.Database)
	}
	if _, err := c.postgresConfig(Target{Socket: "/home/alice/run/mysqld.sock", Engine: config.EnginePostgres}, "alice", "pw"); err == nil {
		t.Error("a socket not named .s.PGSQL.<port> was accepted")
	}
	tcp, err := c.postgresConfig(Target{Host: "db", Port: 5432, Engine: config.EnginePostgres}, "alice", "pw")
	if err != nil || tcp.Database != "postgres" || tcp.TLSConfig == nil || len(tcp.Fallbacks) != 0 {
		t.Errorf("tcp %+v %v", tcp, err)
	}
}
