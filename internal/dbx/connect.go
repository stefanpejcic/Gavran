// SPDX-License-Identifier: GPL-3.0-or-later

// Package dbx opens MySQL, MariaDB and PostgreSQL connections for a user and keeps small pools per session.
package dbx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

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
	Engine config.Engine
	// Database is the PostgreSQL database a connection belongs to; MySQL connections see every database
	Database string
	// Source is the local address to connect from, when the server admits clients by their address
	Source netip.Addr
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
	// Dial replaces the network for PostgreSQL, whose server runs in the browser in the demo.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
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
	} else if t.Source.IsValid() {
		cfg.DialFunc = sourceDial(t.Source)
	}
	return cfg
}

// sourceDial connects from a fixed local address; servers in user-typed modes never get one.
func sourceDial(src netip.Addr) func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, LocalAddr: net.TCPAddrFromAddrPort(netip.AddrPortFrom(src, 0))}
	return d.DialContext
}

// Open connects as user and checks the credentials with a ping.
func (c *Connector) Open(ctx context.Context, t Target, user, password string) (*sql.DB, error) {
	var db *sql.DB
	if t.Engine == config.EnginePostgres {
		cfg, err := c.postgresConfig(t, user, password)
		if err != nil {
			return nil, err
		}
		db = stdlib.OpenDB(*cfg)
	} else {
		conn, err := mysql.NewConnector(c.driverConfig(t, user, password))
		if err != nil {
			return nil, err
		}
		db = sql.OpenDB(conn)
	}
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

// postgresConfig builds a pgx configuration from the target alone: nothing is read from PG* environment variables
// or service files, and every value travels as text through the simple protocol, as MySQL's do.
func (c *Connector) postgresConfig(t Target, user, password string) (*pgx.ConnConfig, error) {
	cfg, err := pgx.ParseConfig("host=localhost sslmode=disable")
	if err != nil {
		return nil, err
	}
	cfg.User = user
	cfg.Password = password
	cfg.Database = t.Database
	if cfg.Database == "" {
		cfg.Database = "postgres"
	}
	cfg.ConnectTimeout = pingTimeout
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.RuntimeParams = map[string]string{"application_name": "gavran", "client_encoding": "UTF8"}
	cfg.Fallbacks = nil
	cfg.TLSConfig = nil
	if t.Socket != "" {
		// pgx takes the socket's folder and finds .s.PGSQL.<port> in it
		dir, name := path.Split(t.Socket)
		port, err := strconv.Atoi(strings.TrimPrefix(name, ".s.PGSQL."))
		if err != nil || !strings.HasPrefix(name, ".s.PGSQL.") {
			return nil, fmt.Errorf("dbx: a PostgreSQL socket is named .s.PGSQL.<port>, not %q", name)
		}
		p, err := port16(port)
		if err != nil {
			return nil, err
		}
		cfg.Host, cfg.Port = strings.TrimSuffix(dir, "/"), p
		return cfg, nil
	}
	p, err := port16(t.Port)
	if err != nil {
		return nil, err
	}
	cfg.Host, cfg.Port = t.Host, p
	if c.TLS != config.TLSNone {
		cfg.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: t.Host, RootCAs: c.RootCAs}
		if c.TLS == config.TLSPreferred {
			cfg.Fallbacks = []*pgconn.FallbackConfig{{Host: cfg.Host, Port: cfg.Port}}
		}
	}
	if c.Dial != nil {
		cfg.DialFunc = c.Dial
	} else if c.Guard {
		lookup := c.Lookup
		if lookup == nil {
			lookup = systemLookup
		}
		cfg.DialFunc = guardedDial(lookup, c.AllowPrivate)
	} else if t.Source.IsValid() {
		cfg.DialFunc = sourceDial(t.Source)
	}
	return cfg, nil
}

func port16(n int) (uint16, error) {
	if n < 1 || n > 65535 {
		return 0, fmt.Errorf("dbx: port %d out of range", n)
	}
	return uint16(n), nil
}

// classify maps driver and network errors onto the few cases the UI explains.
func classify(err error) error {
	var me *mysql.MySQLError
	var pe *pgconn.PgError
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
	case errors.As(err, &pe):
		// 28P01 wrong password, 28000 no such role or not allowed in pg_hba.conf
		if pe.Code == "28P01" || pe.Code == "28000" {
			return fmt.Errorf("%w: %s", ErrInvalidCredentials, pe.Message)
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
