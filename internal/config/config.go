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

// Server is a database server the admin allows.
type Server struct {
	Name string
	Host string
	Port int
}

// Addr returns host:port.
func (s Server) Addr() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// Config holds the validated runtime settings.
type Config struct {
	Listen           string
	TLSCert          string
	TLSKey           string
	TrustProxy       []netip.Prefix
	DBMode           Mode
	DBHosts          []Server
	DBAllowPrivate   bool
	DBTLS            TLSMode
	TLSCA            string
	SecretKey        []byte
	SSOSecret        string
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
	allowPrivate := get("GAVRAN_DB_ALLOW_PRIVATE", "")
	switch c.DBMode {
	case ModeFixed:
		if hosts != "" {
			bad("GAVRAN_DB_HOSTS", "only used when GAVRAN_DB_MODE=list")
		}
		s := Server{Name: host, Host: host, Port: DefaultPort}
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
	default:
		bad("GAVRAN_DB_MODE", "must be fixed, list or any")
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
	if c.SSOSecret != "" {
		if len(c.SSOSecret) < minSSOSecret {
			bad("GAVRAN_SSO_SECRET", "must be at least %d characters", minSSOSecret)
		}
		if c.SSOAdminUser == "" {
			bad("GAVRAN_SSO_ADMIN_USER", "required when GAVRAN_SSO_SECRET is set")
		}
		if c.SSOAdminPassword == "" {
			bad("GAVRAN_SSO_ADMIN_PASSWORD", "required when GAVRAN_SSO_SECRET is set")
		}
		// the token names no server, so the admin account needs exactly one
		if c.DBMode != ModeFixed {
			bad("GAVRAN_DB_MODE", "SSO needs GAVRAN_DB_MODE=fixed")
		}
		g, err := parseGrants(grants)
		if err != nil {
			bad("GAVRAN_SSO_GRANTS", "%v", err)
		}
		c.SSOGrants = g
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
		return nil, errors.New("required when GAVRAN_DB_MODE=list, like Main=db1:3306,Backup=db2")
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
		s := Server{Name: name, Host: addr, Port: DefaultPort}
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
