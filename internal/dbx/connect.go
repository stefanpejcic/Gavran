// SPDX-License-Identifier: GPL-3.0-or-later

// Package dbx opens MySQL and MariaDB connections for a user and keeps one small pool per session.
package dbx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/stefanpejcic/gavran/internal/config"
)

// Errors a login can end in, besides a MySQL error passed through as is.
var (
	ErrInvalidCredentials = errors.New("dbx: invalid credentials")
	ErrUnreachable        = errors.New("dbx: server unreachable")
	ErrTLS                = errors.New("dbx: tls failed")
)

// Target is the server one session talks to: a host and port, or a unix socket.
type Target struct {
	Host   string
	Port   int
	Socket string
}

// Addr returns host:port, or the socket path.
func (t Target) Addr() string {
	if t.Socket != "" {
		return t.Socket
	}
	return net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
}

// Connector builds connections with the configured TLS mode and, for user-typed hosts, the address guard.
type Connector struct {
	TLS     config.TLSMode
	RootCAs *x509.CertPool
	// Guard checks every resolved address, for servers the user typed.
	Guard        bool
	AllowPrivate bool
	Lookup       LookupFunc
	// MaxConns caps the pool of one session.
	MaxConns int
}

const pingTimeout = 10 * time.Second

func (c *Connector) driverConfig(t Target, user, password string) *mysql.Config {
	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = t.Addr()
	cfg.User = user
	cfg.Passwd = password
	cfg.Timeout = pingTimeout
	// works on every MySQL and MariaDB version we support
	cfg.Collation = "utf8mb4_general_ci"
	if t.Socket != "" {
		// a socket stays on this host: no TLS, and no address guard since nothing is resolved
		cfg.Net = "unix"
		return cfg
	}
	if c.TLS != config.TLSNone {
		cfg.TLS = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: t.Host, RootCAs: c.RootCAs}
		cfg.AllowFallbackToPlaintext = c.TLS == config.TLSPreferred
	}
	if c.Guard {
		lookup := c.Lookup
		if lookup == nil {
			lookup = systemLookup
		}
		cfg.DialFunc = guardedDial(lookup, c.AllowPrivate)
	}
	return cfg
}

// Open connects as user and checks the credentials with a ping.
func (c *Connector) Open(ctx context.Context, t Target, user, password string) (*sql.DB, error) {
	conn, err := mysql.NewConnector(c.driverConfig(t, user, password))
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(conn)
	n := c.MaxConns
	if n <= 0 {
		n = 3
	}
	db.SetMaxOpenConns(n)
	db.SetMaxIdleConns(n)
	db.SetConnMaxIdleTime(5 * time.Minute)
	pctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		_ = db.Close()
		return nil, classify(err)
	}
	return db, nil
}

// classify maps driver and network errors onto the few cases the UI explains.
func classify(err error) error {
	var me *mysql.MySQLError
	var cert *tls.CertificateVerificationError
	var unknownCA x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var netErr net.Error
	switch {
	case errors.As(err, &me):
		// 1045 bad password, 1698 auth plugin refused the user
		if me.Number == 1045 || me.Number == 1698 {
			return fmt.Errorf("%w: %s", ErrInvalidCredentials, me.Message)
		}
		return err
	case errors.Is(err, ErrBlockedAddress):
		return err
	case errors.Is(err, mysql.ErrNoTLS), errors.As(err, &cert), errors.As(err, &unknownCA), errors.As(err, &hostname):
		return fmt.Errorf("%w: %w", ErrTLS, err)
	case errors.As(err, &netErr), errors.Is(err, context.DeadlineExceeded), errors.Is(err, mysql.ErrInvalidConn):
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}
