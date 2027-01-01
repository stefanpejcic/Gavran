// SPDX-License-Identifier: GPL-3.0-or-later

// Package config parses and validates Gavran settings from environment variables.
package config

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Mode decides which database servers a user may connect to.
type Mode string

// Supported connection modes.
const (
	ModeFixed Mode = "fixed"
	ModeList  Mode = "list"
	ModeAny   Mode = "any"
	// ModeSocket reaches per-account servers through unix sockets matching one pattern
	ModeSocket Mode = "socket"
)

// SSOMode says how a single sign-on token becomes a MySQL login.
type SSOMode string

// SSO modes: temporary users made by an admin account, or credentials the host app sends encrypted.
const (
	SSOTempUsers   SSOMode = "temp"
	SSOCredentials SSOMode = "credentials"
)

// TLSMode is the transport security used towards the database server.
type TLSMode string

// Supported database TLS modes.
const (
	TLSPreferred TLSMode = "preferred"
	TLSRequired  TLSMode = "required"
	TLSNone      TLSMode = "none"
)

// DefaultPort is the MySQL and MariaDB port.
const DefaultPort = 3306

// PostgresPort is the PostgreSQL port.
const PostgresPort = 5432

// Engine is the kind of database server; the empty value is MySQL or MariaDB, told apart once connected.
type Engine string

// Supported engines.
const (
	EngineMySQL    Engine = ""
	EnginePostgres Engine = "postgres"
)

// Name is the engine's name for messages.
func (e Engine) Name() string {
	if e == EnginePostgres {
		return "PostgreSQL"
	}
	return "MySQL or MariaDB"
}

// Port is the engine's usual port.
func (e Engine) Port() int {
	if e == EnginePostgres {
		return PostgresPort
	}
	return DefaultPort
}

func parseEngine(v string) (Engine, bool) {
	switch strings.ToLower(v) {
	case "", "mysql", "mariadb":
		return EngineMySQL, true
	case "postgres", "postgresql":
		return EnginePostgres, true
	}
	return "", false
}

// Server is a database server the admin allows.
type Server struct {
	Name   string
	Host   string
	Port   int
	Engine Engine
	// Source is the local address connections leave from, for servers that admit by client address
	Source netip.Addr
}

// Addr returns host:port.
func (s Server) Addr() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// Config holds the validated runtime settings.
type Config struct {
	Listen     string
	TLSCert    string
	TLSKey     string
	TrustProxy []netip.Prefix
	DBMode     Mode
	DBHosts    []Server
	// DBEngine is the engine of fixed, any and socket modes; in list mode each server names its own
	DBEngine       Engine
	DBAllowPrivate bool
	DBTLS          TLSMode
	TLSCA          string
	SecretKey      []byte
	SSOSecret      string
	// EmbedSecret admits a panel proxying requests over loopback with the user's login
	EmbedSecret string
	// EmbedFrom are the panel addresses besides loopback that may send embedded requests, for a panel in another container
	EmbedFrom []netip.Prefix
	SSOMode   SSOMode
	// DBSockets is the socket path pattern of socket mode, with one * for the server name
	DBSockets        string
	SSOAdminUser     string
	SSOAdminPassword string
	SSOGrants        string
	SessionTTL       time.Duration
	QueryTimeout     time.Duration
	MaxRows          int
	ImportMaxSize    int64
	DefaultLocale    string
	DefaultTheme     string
	LogLevel         string
	Brand            Brand
}

// HTTPS reports whether Gavran terminates TLS itself.
func (c *Config) HTTPS() bool { return c.TLSCert != "" }

// SSOEnabled reports whether the SSO endpoint is active.
func (c *Config) SSOEnabled() bool { return c.SSOSecret != "" }

// Server finds an allowed server by its name, never by host.
func (c *Config) Server(name string) (Server, bool) {
	for _, s := range c.DBHosts {
		if s.Name == name {
			return s, true
		}
	}
	return Server{}, false
}

// Locales lists the supported UI locales.
var Locales = []string{"en", "sr-Latn"}

// Themes lists the supported theme settings.
var Themes = []string{"system", "light", "dark"}

// dbPrivileges are the database-level privileges SSO may grant; GRANT OPTION is left out on purpose.
var dbPrivileges = []string{
	"ALTER", "ALTER ROUTINE", "CREATE", "CREATE ROUTINE", "CREATE TEMPORARY TABLES", "CREATE VIEW",
	"DELETE", "DELETE HISTORY", "DROP", "EVENT", "EXECUTE", "INDEX", "INSERT", "LOCK TABLES",
	"REFERENCES", "SELECT", "SHOW VIEW", "TRIGGER", "UPDATE",
}

// LookupFunc resolves a host name to addresses.
type LookupFunc func(host string) ([]netip.Addr, error)

// SystemLookup resolves with the default resolver.
func SystemLookup(host string) ([]netip.Addr, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{a}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

const (
	minSSOSecret = 32
	maxRowsLimit = 100000
)

// Load reads all GAVRAN_* variables through getenv and validates them.
func Load(getenv func(string) string, lookup LookupFunc) (*Config, error) {
	var errs []error
	bad := func(name, format string, a ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, a...)))
	}
	get := func(name, def string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return def
	}

	c := &Config{
		Listen:           get("GAVRAN_LISTEN", ":8080"),
		TLSCert:          get("GAVRAN_TLS_CERT", ""),
		TLSKey:           get("GAVRAN_TLS_KEY", ""),
		DBMode:           Mode(get("GAVRAN_DB_MODE", string(ModeFixed))),
		DBTLS:            TLSMode(get("GAVRAN_DB_TLS", string(TLSPreferred))),
		TLSCA:            get("GAVRAN_TLS_CA", ""),
		SSOSecret:        getenv("GAVRAN_SSO_SECRET"),
		EmbedSecret:      getenv("GAVRAN_EMBED_SECRET"),
		SSOAdminUser:     get("GAVRAN_SSO_ADMIN_USER", ""),
		SSOAdminPassword: getenv("GAVRAN_SSO_ADMIN_PASSWORD"),
		DefaultLocale:    get("GAVRAN_DEFAULT_LOCALE", "en"),
		DefaultTheme:     get("GAVRAN_DEFAULT_THEME", "system"),
		LogLevel:         get("GAVRAN_LOG_LEVEL", "info"),
	}

	switch {
	case c.TLSCert != "" && c.TLSKey == "":
		bad("GAVRAN_TLS_KEY", "required when GAVRAN_TLS_CERT is set")
	case c.TLSKey != "" && c.TLSCert == "":
		bad("GAVRAN_TLS_CERT", "required when GAVRAN_TLS_KEY is set")
	}

	if v := get("GAVRAN_TRUST_PROXY", ""); v != "" {
		for _, s := range strings.Split(v, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			p, err := netip.ParsePrefix(s)
			if err != nil {
				bad("GAVRAN_TRUST_PROXY", "invalid CIDR %q", s)
				continue
			}
			c.TrustProxy = append(c.TrustProxy, p.Masked())
		}
	}

	host, port, hosts := get("GAVRAN_DB_HOST", ""), get("GAVRAN_DB_PORT", ""), get("GAVRAN_DB_HOSTS", "")
	sockets := get("GAVRAN_DB_SOCKETS", "")
	if sockets != "" && c.DBMode != ModeSocket {
		bad("GAVRAN_DB_SOCKETS", "only used when GAVRAN_DB_MODE=socket")
	}
	allowPrivate := get("GAVRAN_DB_ALLOW_PRIVATE", "")
	engineVar := get("GAVRAN_DB_ENGINE", "")
	if e, ok := parseEngine(engineVar); ok {
		c.DBEngine = e
	} else {
		bad("GAVRAN_DB_ENGINE", "must be mysql or postgres")
	}
	if engineVar != "" && c.DBMode == ModeList {
		bad("GAVRAN_DB_ENGINE", "not used when GAVRAN_DB_MODE=list, give each server a scheme like postgres://host")
	}
	switch c.DBMode {
	case ModeFixed:
		if hosts != "" {
			bad("GAVRAN_DB_HOSTS", "only used when GAVRAN_DB_MODE=list")
		}
		s := Server{Name: host, Host: host, Port: c.DBEngine.Port(), Engine: c.DBEngine}
		switch {
		case host == "":
			bad("GAVRAN_DB_HOST", "required when GAVRAN_DB_MODE=fixed")
		case strings.ContainsAny(host, ":/ ") && !isIPv6(host):
			bad("GAVRAN_DB_HOST", "must be a bare host name or IP, put the port in GAVRAN_DB_PORT")
		}
		if port != "" {
			p, err := parsePort(port)
			if err != nil {
				bad("GAVRAN_DB_PORT", "%v", err)
			}
			s.Port = p
		}
		c.DBHosts = []Server{s}
	case ModeList:
		if host != "" {
			bad("GAVRAN_DB_HOST", "not used when GAVRAN_DB_MODE=list, use GAVRAN_DB_HOSTS")
		}
		if port != "" {
			bad("GAVRAN_DB_PORT", "not used when GAVRAN_DB_MODE=list, put ports in GAVRAN_DB_HOSTS")
		}
		list, err := parseHosts(hosts)
		if err != nil {
			bad("GAVRAN_DB_HOSTS", "%v", err)
		}
		c.DBHosts = list
	case ModeAny:
		if host != "" || port != "" || hosts != "" {
			bad("GAVRAN_DB_HOST", "GAVRAN_DB_HOST, GAVRAN_DB_PORT and GAVRAN_DB_HOSTS are not used when GAVRAN_DB_MODE=any")
		}
	case ModeSocket:
		if host != "" || port != "" || hosts != "" {
			bad("GAVRAN_DB_HOST", "GAVRAN_DB_HOST, GAVRAN_DB_PORT and GAVRAN_DB_HOSTS are not used when GAVRAN_DB_MODE=socket")
		}
		if err := checkSocketPattern(sockets); err != nil {
			bad("GAVRAN_DB_SOCKETS", "%v", err)
		}
		c.DBSockets = sockets
	default:
		bad("GAVRAN_DB_MODE", "must be fixed, list, any or socket")
	}

	if allowPrivate != "" {
		v, err := strconv.ParseBool(allowPrivate)
		switch {
		case err != nil:
			bad("GAVRAN_DB_ALLOW_PRIVATE", "must be true or false")
		case c.DBMode != ModeAny:
			bad("GAVRAN_DB_ALLOW_PRIVATE", "only used when GAVRAN_DB_MODE=any")
		default:
			c.DBAllowPrivate = v
		}
	}

	// a unix socket never leaves the host, and MySQL offers no TLS on it
	if c.DBMode == ModeSocket {
		if c.DBTLS == TLSRequired || c.TLSCA != "" {
			bad("GAVRAN_DB_TLS", "TLS does not apply when GAVRAN_DB_MODE=socket")
		}
		c.DBTLS = TLSNone
	}
	switch c.DBTLS {
	case TLSPreferred, TLSRequired:
	case TLSNone:
		if c.TLSCA != "" {
			bad("GAVRAN_TLS_CA", "has no effect with GAVRAN_DB_TLS=none")
		}
		if c.DBMode == ModeAny {
			bad("GAVRAN_DB_TLS", "none is not allowed when GAVRAN_DB_MODE=any")
		}
		for _, s := range c.DBHosts {
			if err := requirePrivate(s.Host, lookup); err != nil {
				bad("GAVRAN_DB_TLS", "none is only allowed for loopback or private hosts: %v", err)
			}
		}
	default:
		bad("GAVRAN_DB_TLS", "must be preferred, required or none")
	}

	if k := getenv("GAVRAN_SECRET_KEY"); k == "" {
		bad("GAVRAN_SECRET_KEY", "required (32 random bytes, base64)")
	} else if key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k)); err != nil {
		bad("GAVRAN_SECRET_KEY", "not valid base64")
	} else if len(key) != 32 {
		bad("GAVRAN_SECRET_KEY", "must decode to 32 bytes, got %d", len(key))
	} else {
		c.SecretKey = key
	}

	grants := get("GAVRAN_SSO_GRANTS", "")
	if c.EmbedSecret != "" {
		if len(c.EmbedSecret) < minSSOSecret {
			bad("GAVRAN_EMBED_SECRET", "must be at least %d characters", minSSOSecret)
		}
		if c.DBMode == ModeAny {
			bad("GAVRAN_EMBED_SECRET", "not allowed when GAVRAN_DB_MODE=any, the panel names a configured server")
		}
	}
	if from := get("GAVRAN_EMBED_FROM", ""); from != "" {
		if c.EmbedSecret == "" {
			bad("GAVRAN_EMBED_FROM", "only used with GAVRAN_EMBED_SECRET")
		}
		for _, s := range strings.Split(from, ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(s))
			if err != nil {
				bad("GAVRAN_EMBED_FROM", "invalid CIDR %q", strings.TrimSpace(s))
				continue
			}
			c.EmbedFrom = append(c.EmbedFrom, p.Masked())
		}
	}
	if c.SSOSecret != "" {
		if len(c.SSOSecret) < minSSOSecret {
			bad("GAVRAN_SSO_SECRET", "must be at least %d characters", minSSOSecret)
		}
		if c.SSOAdminUser == "" && c.SSOAdminPassword == "" {
			// without an admin account the host app sends the MySQL login itself, encrypted
			c.SSOMode = SSOCredentials
			if grants != "" {
				bad("GAVRAN_SSO_GRANTS", "only used with GAVRAN_SSO_ADMIN_USER")
			}
			// a token must not be able to point Gavran at any host
			if c.DBMode == ModeAny {
				bad("GAVRAN_DB_MODE", "SSO is not available when GAVRAN_DB_MODE=any")
			}
		} else {
			c.SSOMode = SSOTempUsers
			if c.SSOAdminUser == "" {
				bad("GAVRAN_SSO_ADMIN_USER", "required when GAVRAN_SSO_ADMIN_PASSWORD is set")
			}
			if c.SSOAdminPassword == "" {
				bad("GAVRAN_SSO_ADMIN_PASSWORD", "required when GAVRAN_SSO_ADMIN_USER is set")
			}
			// the token names no server, so the admin account needs exactly one
			if c.DBMode != ModeFixed {
				bad("GAVRAN_DB_MODE", "SSO with temporary users needs GAVRAN_DB_MODE=fixed")
			}
			// a temporary PostgreSQL role works as the databases' owner, so grants do not apply
			if c.DBEngine == EnginePostgres && grants != "" {
				bad("GAVRAN_SSO_GRANTS", "does not apply to PostgreSQL, where temporary roles act as the databases' owner")
			}
			g, err := parseGrants(grants)
			if err != nil {
				bad("GAVRAN_SSO_GRANTS", "%v", err)
			}
			c.SSOGrants = g
		}
	} else if c.SSOAdminUser != "" || c.SSOAdminPassword != "" || grants != "" {
		bad("GAVRAN_SSO_SECRET", "required when other GAVRAN_SSO_* variables are set")
	}

	c.SessionTTL = duration(get, bad, "GAVRAN_SESSION_TTL", 12*time.Hour)
	c.QueryTimeout = duration(get, bad, "GAVRAN_QUERY_TIMEOUT", 5*time.Minute)

	c.MaxRows = 1000
	if v := get("GAVRAN_MAX_ROWS", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxRowsLimit {
			bad("GAVRAN_MAX_ROWS", "must be 1-%d", maxRowsLimit)
		} else {
			c.MaxRows = n
		}
	}

	c.ImportMaxSize = 512 << 20
	if v := get("GAVRAN_IMPORT_MAX_SIZE", ""); v != "" {
		n, err := parseSize(v)
		if err != nil {
			bad("GAVRAN_IMPORT_MAX_SIZE", "must be a size like 512M or 2G")
		} else {
			c.ImportMaxSize = n
		}
	}

	if !slices.Contains(Locales, c.DefaultLocale) {
		bad("GAVRAN_DEFAULT_LOCALE", "must be one of %s", strings.Join(Locales, ", "))
	}
	if !slices.Contains(Themes, c.DefaultTheme) {
		bad("GAVRAN_DEFAULT_THEME", "must be one of %s", strings.Join(Themes, ", "))
	}
	if !slices.Contains([]string{"debug", "info", "warn", "error"}, c.LogLevel) {
		bad("GAVRAN_LOG_LEVEL", "must be one of debug, info, warn, error")
	}
	c.Brand = loadBrand(get, bad)

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

func duration(get func(string, string) string, bad func(string, string, ...any), name string, def time.Duration) time.Duration {
	v := get(name, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		bad(name, "must be a positive duration like %s", def)
		return def
	}
	return d
}

func parsePort(s string) (int, error) {
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("port %q must be 1-65535", s)
	}
	return p, nil
}

func isIPv6(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is6()
}

// parseHosts reads "name=host[:port],..." into servers.
func parseHosts(v string) ([]Server, error) {
	if v == "" {
		return nil, errors.New("required when GAVRAN_DB_MODE=list, like Main=db1:3306,Reports=postgres://db2")
	}
	var list []Server
	for _, entry := range strings.Split(v, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name, addr, ok := strings.Cut(entry, "=")
		name, addr = strings.TrimSpace(name), strings.TrimSpace(addr)
		if !ok || name == "" || addr == "" {
			return nil, fmt.Errorf("entry %q must be name=host:port", entry)
		}
		// an optional scheme names the engine; without one it is MySQL or MariaDB
		var engine Engine
		if scheme, rest, ok := strings.Cut(addr, "://"); ok {
			e, known := parseEngine(scheme)
			if !known || scheme == "" {
				return nil, fmt.Errorf("entry %q: unknown scheme %q, use mysql:// or postgres://", entry, scheme)
			}
			engine, addr = e, rest
		}
		addr, query, hasQuery := strings.Cut(addr, "?")
		var source netip.Addr
		if hasQuery {
			v, ok := strings.CutPrefix(query, "source=")
			a, err := netip.ParseAddr(v)
			if !ok || err != nil || a.Zone() != "" {
				return nil, fmt.Errorf("entry %q: the only option is source=<local IP address>", entry)
			}
			source = a
		}
		if strings.ContainsAny(addr, "/?@ ") {
			return nil, fmt.Errorf("entry %q: only a host and port go here", entry)
		}
		s := Server{Name: name, Host: addr, Port: engine.Port(), Engine: engine, Source: source}
		if h, p, err := net.SplitHostPort(addr); err == nil {
			port, err := parsePort(p)
			if err != nil {
				return nil, fmt.Errorf("entry %q: %w", entry, err)
			}
			s.Host, s.Port = h, port
		} else if strings.Contains(addr, ":") && !isIPv6(addr) {
			return nil, fmt.Errorf("entry %q has an invalid address", entry)
		}
		if slices.ContainsFunc(list, func(o Server) bool { return o.Name == name }) {
			return nil, fmt.Errorf("duplicate name %q", name)
		}
		list = append(list, s)
	}
	if len(list) == 0 {
		return nil, errors.New("no servers listed")
	}
	return list, nil
}

// parseGrants normalizes the privilege list, which ends up inside a GRANT statement, so only known names pass.
func parseGrants(v string) (string, error) {
	if v == "" {
		return "ALL PRIVILEGES", nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.Join(strings.Fields(strings.ToUpper(p)), " ")
		if p == "" {
			continue
		}
		if p == "ALL" || p == "ALL PRIVILEGES" {
			p = "ALL PRIVILEGES"
		} else if !slices.Contains(dbPrivileges, p) {
			return "", fmt.Errorf("unknown or disallowed privilege %q", p)
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return "", errors.New("no privileges listed")
	}
	if len(out) > 1 && slices.Contains(out, "ALL PRIVILEGES") {
		return "", errors.New("ALL PRIVILEGES cannot be combined with other privileges")
	}
	return strings.Join(out, ", "), nil
}

func parseSize(v string) (int64, error) {
	mult := int64(1)
	switch strings.ToUpper(v[len(v)-1:]) {
	case "K":
		mult = 1 << 10
	case "M":
		mult = 1 << 20
	case "G":
		mult = 1 << 30
	}
	if mult > 1 {
		v = v[:len(v)-1]
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 || n > (1<<62)/mult {
		return 0, errors.New("invalid size")
	}
	return n * mult, nil
}

func requirePrivate(host string, lookup LookupFunc) error {
	addrs, err := lookup(host)
	if err != nil {
		return fmt.Errorf("%q: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("%q resolved to no addresses", host)
	}
	for _, a := range addrs {
		a = a.Unmap()
		if !a.IsLoopback() && !a.IsPrivate() {
			return fmt.Errorf("%q resolves to public address %s", host, a)
		}
	}
	return nil
}

// checkSocketPattern accepts one absolute path with exactly one * standing for a whole path segment's name,
// or a list of them named like MySQL=/home/*/mysqld.sock,PostgreSQL=/home/*/.s.PGSQL.5432.
func checkSocketPattern(p string) error {
	if p == "" {
		return fmt.Errorf("required when GAVRAN_DB_MODE=socket, for example /home/*/mysqld.sock")
	}
	if !strings.Contains(p, "=") {
		if strings.Contains(p, ",") {
			return fmt.Errorf("several sockets need a name each, like MySQL=/home/*/mysqld.sock,PostgreSQL=/home/*/.s.PGSQL.5432")
		}
		return checkOneSocket(p)
	}
	seen := map[string]bool{}
	for _, item := range strings.Split(p, ",") {
		label, path, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || !socketLabelRe.MatchString(label) {
			return fmt.Errorf("%q: each socket is name=path, the name in letters, digits, _ and -", item)
		}
		if seen[label] {
			return fmt.Errorf("%q is named twice", label)
		}
		seen[label] = true
		if err := checkOneSocket(path); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
	}
	return nil
}

func checkOneSocket(p string) error {
	switch {
	case !strings.HasPrefix(p, "/"):
		return fmt.Errorf("must be an absolute path")
	case strings.Count(p, "*") != 1:
		return fmt.Errorf("must hold exactly one *, which stands for the server name")
	case strings.Contains(p, "/../") || strings.HasSuffix(p, "/..") || strings.Contains(p, "/./"):
		return fmt.Errorf("must not hold . or .. segments")
	}
	return nil
}

var socketLabelRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,31}$`)

// socketNameRe limits socket server names, so a name can never step out of its path segment.
var socketNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// SocketPath returns the socket of the named server in socket mode, or false for a name that is not allowed.
func (c *Config) SocketPath(name string) (string, bool) {
	return SocketPath(c.DBSockets, name)
}

// SocketPath fills the pattern's * with name, refusing names with slashes, dots only or other surprises.
func SocketPath(pattern, name string) (string, bool) {
	p, _, ok := SocketTarget(pattern, EngineMySQL, name)
	return p, ok
}

// SocketTarget returns the socket and engine of a server in socket mode. With one pattern the server is the
// name in place of *, on the configured engine; with a named list it is "Name:name", and a socket called
// .s.PGSQL.<port> is PostgreSQL's.
func SocketTarget(pattern string, engine Engine, server string) (string, Engine, bool) {
	name := server
	if strings.Contains(pattern, "=") {
		label, rest, ok := strings.Cut(server, ":")
		if !ok {
			return "", "", false
		}
		list := pattern
		pattern, name = "", rest
		for _, item := range strings.Split(list, ",") {
			if l, p, _ := strings.Cut(strings.TrimSpace(item), "="); l == label {
				pattern = p
			}
		}
		if pattern == "" {
			return "", "", false
		}
		engine = EngineMySQL
		if strings.HasPrefix(path.Base(pattern), ".s.PGSQL.") {
			engine = EnginePostgres
		}
	}
	if !socketNameRe.MatchString(name) || strings.Contains(name, "..") {
		return "", "", false
	}
	return strings.Replace(pattern, "*", name, 1), engine, true
}
