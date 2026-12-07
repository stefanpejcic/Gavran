// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/base64"
	"net/netip"
	"strings"
	"testing"
	"time"
)

var testKey = base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func base() map[string]string {
	return map[string]string{
		"GAVRAN_DB_HOST":    "db.example.com",
		"GAVRAN_SECRET_KEY": testKey,
	}
}

func with(kv ...string) map[string]string {
	m := base()
	for i := 0; i < len(kv); i += 2 {
		if kv[i+1] == "" {
			delete(m, kv[i])
			continue
		}
		m[kv[i]] = kv[i+1]
	}
	return m
}

func publicLookup(string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
}

func privateLookup(string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("10.0.0.5")}, nil
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(base()), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":8080" {
		t.Errorf("Listen = %q", c.Listen)
	}
	if c.DBMode != ModeFixed || len(c.DBHosts) != 1 || c.DBHosts[0] != (Server{Name: "db.example.com", Host: "db.example.com", Port: 3306}) {
		t.Errorf("mode %q hosts %+v", c.DBMode, c.DBHosts)
	}
	if c.DBTLS != TLSPreferred {
		t.Errorf("DBTLS = %q", c.DBTLS)
	}
	if c.SessionTTL != 12*time.Hour || c.QueryTimeout != 5*time.Minute {
		t.Errorf("SessionTTL = %v QueryTimeout = %v", c.SessionTTL, c.QueryTimeout)
	}
	if c.MaxRows != 1000 || c.ImportMaxSize != 512<<20 {
		t.Errorf("MaxRows = %d ImportMaxSize = %d", c.MaxRows, c.ImportMaxSize)
	}
	if c.DefaultLocale != "en" || c.DefaultTheme != "system" || c.LogLevel != "info" {
		t.Errorf("defaults = %q %q %q", c.DefaultLocale, c.DefaultTheme, c.LogLevel)
	}
	if len(c.SecretKey) != 32 || c.HTTPS() || c.SSOEnabled() {
		t.Errorf("key %d https %v sso %v", len(c.SecretKey), c.HTTPS(), c.SSOEnabled())
	}
}

func TestFixedPort(t *testing.T) {
	c, err := Load(env(with("GAVRAN_DB_PORT", "3307")), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if c.DBHosts[0].Port != 3307 || c.DBHosts[0].Addr() != "db.example.com:3307" {
		t.Errorf("hosts = %+v", c.DBHosts)
	}
}

func TestListMode(t *testing.T) {
	c, err := Load(env(with(
		"GAVRAN_DB_MODE", "list",
		"GAVRAN_DB_HOST", "",
		"GAVRAN_DB_HOSTS", "Primary=db1.example.com:3306, Replica = [2001:db8::1]:3307,local=db3",
	)), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	want := []Server{
		{Name: "Primary", Host: "db1.example.com", Port: 3306},
		{Name: "Replica", Host: "2001:db8::1", Port: 3307},
		{Name: "local", Host: "db3", Port: 3306},
	}
	if len(c.DBHosts) != len(want) {
		t.Fatalf("hosts = %+v", c.DBHosts)
	}
	for i := range want {
		if c.DBHosts[i] != want[i] {
			t.Errorf("host %d = %+v, want %+v", i, c.DBHosts[i], want[i])
		}
	}
	if s, ok := c.Server("Replica"); !ok || s.Addr() != "[2001:db8::1]:3307" {
		t.Errorf("Server(Replica) = %+v %v", s, ok)
	}
	if _, ok := c.Server("db1.example.com"); ok {
		t.Error("Server must match names, not hosts")
	}
}

func TestAnyMode(t *testing.T) {
	c, err := Load(env(with("GAVRAN_DB_MODE", "any", "GAVRAN_DB_HOST", "", "GAVRAN_DB_ALLOW_PRIVATE", "true")), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if c.DBMode != ModeAny || len(c.DBHosts) != 0 || !c.DBAllowPrivate {
		t.Errorf("c = %+v", c)
	}
}

func TestSSO(t *testing.T) {
	c, err := Load(env(with(
		"GAVRAN_SSO_SECRET", strings.Repeat("s", 32),
		"GAVRAN_SSO_ADMIN_USER", "gavran_admin",
		"GAVRAN_SSO_ADMIN_PASSWORD", "pw",
		"GAVRAN_SSO_GRANTS", "select, insert,UPDATE",
	)), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if !c.SSOEnabled() || c.SSOGrants != "SELECT, INSERT, UPDATE" {
		t.Errorf("sso %v grants %q", c.SSOEnabled(), c.SSOGrants)
	}

	c, err = Load(env(with(
		"GAVRAN_SSO_SECRET", strings.Repeat("s", 32),
		"GAVRAN_SSO_ADMIN_USER", "gavran_admin",
		"GAVRAN_SSO_ADMIN_PASSWORD", "pw",
	)), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if c.SSOGrants != "ALL PRIVILEGES" {
		t.Errorf("default grants %q", c.SSOGrants)
	}
}

func TestImportSize(t *testing.T) {
	for in, want := range map[string]int64{"1024": 1024, "10K": 10 << 10, "64M": 64 << 20, "2G": 2 << 30, "5m": 5 << 20} {
		c, err := Load(env(with("GAVRAN_IMPORT_MAX_SIZE", in)), publicLookup)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if c.ImportMaxSize != want {
			t.Errorf("%s = %d, want %d", in, c.ImportMaxSize, want)
		}
	}
}

func TestTLSNoneOnPrivateHost(t *testing.T) {
	if _, err := Load(env(with("GAVRAN_DB_TLS", "none")), privateLookup); err != nil {
		t.Fatal(err)
	}
}

func TestTrustProxy(t *testing.T) {
	c, err := Load(env(with("GAVRAN_TRUST_PROXY", "10.0.0.1/8, 192.168.1.0/24")), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustProxy) != 2 || c.TrustProxy[0].String() != "10.0.0.0/8" {
		t.Errorf("TrustProxy = %v", c.TrustProxy)
	}
}

func TestInvalid(t *testing.T) {
	sso := []string{"GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_SSO_ADMIN_USER", "a", "GAVRAN_SSO_ADMIN_PASSWORD", "p"}
	cases := []struct {
		name   string
		env    map[string]string
		lookup LookupFunc
		want   string
	}{
		{"no secret key", with("GAVRAN_SECRET_KEY", ""), nil, "GAVRAN_SECRET_KEY"},
		{"bad base64 key", with("GAVRAN_SECRET_KEY", "!!!"), nil, "GAVRAN_SECRET_KEY"},
		{"short key", with("GAVRAN_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte("short"))), nil, "GAVRAN_SECRET_KEY"},
		{"cert without key", with("GAVRAN_TLS_CERT", "/c.pem"), nil, "GAVRAN_TLS_KEY"},
		{"key without cert", with("GAVRAN_TLS_KEY", "/k.pem"), nil, "GAVRAN_TLS_CERT"},
		{"bad proxy", with("GAVRAN_TRUST_PROXY", "nope"), nil, "GAVRAN_TRUST_PROXY"},
		{"bad mode", with("GAVRAN_DB_MODE", "all"), nil, "GAVRAN_DB_MODE"},
		{"fixed without host", with("GAVRAN_DB_HOST", ""), nil, "GAVRAN_DB_HOST"},
		{"fixed with list", with("GAVRAN_DB_HOSTS", "a=b"), nil, "GAVRAN_DB_HOSTS"},
		{"fixed with allow private", with("GAVRAN_DB_ALLOW_PRIVATE", "true"), nil, "GAVRAN_DB_ALLOW_PRIVATE"},
		{"bad port", with("GAVRAN_DB_PORT", "70000"), nil, "GAVRAN_DB_PORT"},
		{"host with port", with("GAVRAN_DB_HOST", "db:3306"), nil, "GAVRAN_DB_HOST"},
		{"list without hosts", with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", ""), nil, "GAVRAN_DB_HOSTS"},
		{"list with host", with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOSTS", "a=b"), nil, "GAVRAN_DB_HOST"},
		{"list with port", with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "a=b", "GAVRAN_DB_PORT", "3306"), nil, "GAVRAN_DB_PORT"},
		{"list entry without name", with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "db1:3306"), nil, "GAVRAN_DB_HOSTS"},
		{"list duplicate name", with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "a=b,a=c"), nil, "GAVRAN_DB_HOSTS"},
		{"list bad port", with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "a=b:x"), nil, "GAVRAN_DB_HOSTS"},
		{"any with host", with("GAVRAN_DB_MODE", "any"), nil, "GAVRAN_DB_HOST"},
		{"bad allow private", with("GAVRAN_DB_MODE", "any", "GAVRAN_DB_HOST", "", "GAVRAN_DB_ALLOW_PRIVATE", "maybe"), nil, "GAVRAN_DB_ALLOW_PRIVATE"},
		{"bad db tls", with("GAVRAN_DB_TLS", "skip-verify"), nil, "GAVRAN_DB_TLS"},
		{"tls none on public host", with("GAVRAN_DB_TLS", "none"), publicLookup, "GAVRAN_DB_TLS"},
		{"tls none in any mode", with("GAVRAN_DB_MODE", "any", "GAVRAN_DB_HOST", "", "GAVRAN_DB_TLS", "none"), privateLookup, "GAVRAN_DB_TLS"},
		{"tls ca with none", with("GAVRAN_DB_TLS", "none", "GAVRAN_TLS_CA", "/ca.pem"), privateLookup, "GAVRAN_TLS_CA"},
		{"short sso secret", with("GAVRAN_SSO_SECRET", "short", "GAVRAN_SSO_ADMIN_USER", "a", "GAVRAN_SSO_ADMIN_PASSWORD", "p"), nil, "GAVRAN_SSO_SECRET"},
		{"sso password without admin", with("GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_SSO_ADMIN_PASSWORD", "p"), nil, "GAVRAN_SSO_ADMIN_USER"},
		{"credentials sso with grants", with("GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_SSO_GRANTS", "SELECT"), nil, "GAVRAN_SSO_GRANTS"},
		{"credentials sso in any mode", with("GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_DB_MODE", "any", "GAVRAN_DB_HOST", ""), nil, "GAVRAN_DB_MODE"},
		{"temp sso in socket mode", with(append(sso, "GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", "/home/*/sockets/mysqld/mysqld.sock")...), nil, "GAVRAN_DB_MODE"},
		{"socket without pattern", with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", ""), nil, "GAVRAN_DB_SOCKETS"},
		{"socket with host", with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_SOCKETS", "/home/*/m.sock"), nil, "GAVRAN_DB_HOST"},
		{"socket relative", with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", "home/*/m.sock"), nil, "GAVRAN_DB_SOCKETS"},
		{"socket two stars", with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", "/home/*/*.sock"), nil, "GAVRAN_DB_SOCKETS"},
		{"socket dotdot", with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", "/home/../*/m.sock"), nil, "GAVRAN_DB_SOCKETS"},
		{"sockets outside socket mode", with("GAVRAN_DB_SOCKETS", "/home/*/m.sock"), nil, "GAVRAN_DB_SOCKETS"},
		{"socket with tls", with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", "/home/*/sockets/mysqld/mysqld.sock", "GAVRAN_DB_TLS", "required"), nil, "GAVRAN_DB_TLS"},
		{"sso without password", with("GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_SSO_ADMIN_USER", "a"), nil, "GAVRAN_SSO_ADMIN_PASSWORD"},
		{"sso admin without secret", with("GAVRAN_SSO_ADMIN_USER", "a"), nil, "GAVRAN_SSO_SECRET"},
		{"sso grants without secret", with("GAVRAN_SSO_GRANTS", "SELECT"), nil, "GAVRAN_SSO_SECRET"},
		{"sso in any mode", with(append(sso, "GAVRAN_DB_MODE", "any", "GAVRAN_DB_HOST", "")...), nil, "GAVRAN_DB_MODE"},
		{"sso unknown grant", with(append(sso, "GAVRAN_SSO_GRANTS", "SELECT; DROP USER x")...), nil, "GAVRAN_SSO_GRANTS"},
		{"sso grant option", with(append(sso, "GAVRAN_SSO_GRANTS", "GRANT OPTION")...), nil, "GAVRAN_SSO_GRANTS"},
		{"sso all mixed", with(append(sso, "GAVRAN_SSO_GRANTS", "ALL PRIVILEGES, SELECT")...), nil, "GAVRAN_SSO_GRANTS"},
		{"bad ttl", with("GAVRAN_SESSION_TTL", "-1h"), nil, "GAVRAN_SESSION_TTL"},
		{"bad timeout", with("GAVRAN_QUERY_TIMEOUT", "soon"), nil, "GAVRAN_QUERY_TIMEOUT"},
		{"bad max rows", with("GAVRAN_MAX_ROWS", "0"), nil, "GAVRAN_MAX_ROWS"},
		{"huge max rows", with("GAVRAN_MAX_ROWS", "10000000"), nil, "GAVRAN_MAX_ROWS"},
		{"bad import size", with("GAVRAN_IMPORT_MAX_SIZE", "lots"), nil, "GAVRAN_IMPORT_MAX_SIZE"},
		{"bad locale", with("GAVRAN_DEFAULT_LOCALE", "xx"), nil, "GAVRAN_DEFAULT_LOCALE"},
		{"bad theme", with("GAVRAN_DEFAULT_THEME", "pink"), nil, "GAVRAN_DEFAULT_THEME"},
		{"bad log level", with("GAVRAN_LOG_LEVEL", "loud"), nil, "GAVRAN_LOG_LEVEL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := tc.lookup
			if lookup == nil {
				lookup = publicLookup
			}
			_, err := Load(env(tc.env), lookup)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want mention of %s", err, tc.want)
			}
		})
	}
}

func TestReportsAllErrors(t *testing.T) {
	_, err := Load(env(map[string]string{"GAVRAN_LOG_LEVEL": "loud"}), publicLookup)
	if err == nil {
		t.Fatal("want error")
	}
	for _, name := range []string{"GAVRAN_DB_HOST", "GAVRAN_SECRET_KEY", "GAVRAN_LOG_LEVEL"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("missing %s in %v", name, err)
		}
	}
}

func TestSocketMode(t *testing.T) {
	c, err := Load(env(with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", "/home/*/sockets/mysqld/mysqld.sock", "GAVRAN_SSO_SECRET", strings.Repeat("s", 32))), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if c.DBMode != ModeSocket || c.DBTLS != TLSNone || c.SSOMode != SSOCredentials {
		t.Errorf("%+v", c)
	}
	if p, ok := c.SocketPath("alice"); !ok || p != "/home/alice/sockets/mysqld/mysqld.sock" {
		t.Errorf("%q %v", p, ok)
	}
	for _, name := range []string{"", "..", "a/b", "../etc", ".hidden", "a..b", "x y", strings.Repeat("a", 65), "a*"} {
		if _, ok := c.SocketPath(name); ok {
			t.Errorf("%q accepted", name)
		}
	}
	c, err = Load(env(with("GAVRAN_SSO_SECRET", strings.Repeat("s", 32))), publicLookup)
	if err != nil || c.SSOMode != SSOCredentials {
		t.Errorf("credentials sso in fixed mode: %v %v", c, err)
	}
}

func TestSocketList(t *testing.T) {
	pattern := "MySQL=/home/*/sockets/mysqld/mysqld.sock,PostgreSQL=/home/*/sockets/postgres/.s.PGSQL.5432"
	c, err := Load(env(with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", pattern, "GAVRAN_SSO_SECRET", strings.Repeat("s", 32))), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		server, path string
		engine       Engine
	}{
		{"MySQL:alice", "/home/alice/sockets/mysqld/mysqld.sock", EngineMySQL},
		{"PostgreSQL:alice", "/home/alice/sockets/postgres/.s.PGSQL.5432", EnginePostgres},
	}
	for _, tc := range cases {
		p, e, ok := SocketTarget(c.DBSockets, c.DBEngine, tc.server)
		if !ok || p != tc.path || e != tc.engine {
			t.Errorf("%s: %q %q %v", tc.server, p, e, ok)
		}
	}
	for _, server := range []string{"alice", "Other:alice", "MySQL:", "MySQL:../x", ":alice", "MySQL:a:b"} {
		if _, _, ok := SocketTarget(c.DBSockets, c.DBEngine, server); ok {
			t.Errorf("%q accepted", server)
		}
	}
	// one pattern without a label keeps plain names and the configured engine
	if p, e, ok := SocketTarget("/run/*/.s.PGSQL.5432", EnginePostgres, "bob"); !ok || p != "/run/bob/.s.PGSQL.5432" || e != EnginePostgres {
		t.Errorf("%q %q %v", p, e, ok)
	}
	for _, bad := range []string{"MySQL=/a/*/x.sock,MySQL=/b/*/y.sock", "My SQL=/a/*/x.sock", "MySQL=a/*/x.sock", "/a/*/x.sock,/b/*/y.sock", "MySQL=/a/x.sock"} {
		if _, err := Load(env(with("GAVRAN_DB_MODE", "socket", "GAVRAN_DB_HOST", "", "GAVRAN_DB_SOCKETS", bad)), publicLookup); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestPostgresServers(t *testing.T) {
	c, err := Load(env(with(
		"GAVRAN_DB_MODE", "list",
		"GAVRAN_DB_HOST", "",
		"GAVRAN_DB_HOSTS", "PostgreSQL 17=postgres://pg17:5433, PostgreSQL 16=postgres://pg16, MySQL=mysql://db1, Plain=db2:3307",
	)), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	want := []Server{
		{Name: "PostgreSQL 17", Host: "pg17", Port: 5433, Engine: EnginePostgres},
		{Name: "PostgreSQL 16", Host: "pg16", Port: PostgresPort, Engine: EnginePostgres},
		{Name: "MySQL", Host: "db1", Port: DefaultPort},
		{Name: "Plain", Host: "db2", Port: 3307},
	}
	if len(c.DBHosts) != len(want) {
		t.Fatalf("hosts = %+v", c.DBHosts)
	}
	for i := range want {
		if c.DBHosts[i] != want[i] {
			t.Errorf("host %d = %+v, want %+v", i, c.DBHosts[i], want[i])
		}
	}

	c, err = Load(env(with("GAVRAN_DB_ENGINE", "postgres")), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if s := c.DBHosts[0]; s.Engine != EnginePostgres || s.Port != PostgresPort {
		t.Errorf("fixed postgres = %+v", s)
	}
	if _, err := Load(env(with("GAVRAN_DB_ENGINE", "postgres", "GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_SSO_ADMIN_USER", "a", "GAVRAN_SSO_ADMIN_PASSWORD", "p")), publicLookup); err != nil {
		t.Errorf("sso with temporary roles on postgres: %v", err)
	}
	if s := c.DBHosts[0]; s.Engine.Name() != "PostgreSQL" {
		t.Errorf("name %q", s.Engine.Name())
	}

	for _, bad := range []map[string]string{
		with("GAVRAN_DB_ENGINE", "oracle"),
		with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "x=sqlite://file"),
		with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "x=postgres://h/db"),
		with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", "x=db", "GAVRAN_DB_ENGINE", "postgres"),
		// a temporary PostgreSQL role acts as the owner, so grants do not apply
		with("GAVRAN_DB_ENGINE", "postgres", "GAVRAN_SSO_SECRET", strings.Repeat("s", 32), "GAVRAN_SSO_ADMIN_USER", "a", "GAVRAN_SSO_ADMIN_PASSWORD", "p", "GAVRAN_SSO_GRANTS", "SELECT"),
	} {
		if _, err := Load(env(bad), publicLookup); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestServerSource(t *testing.T) {
	c, err := Load(env(with(
		"GAVRAN_DB_MODE", "list",
		"GAVRAN_DB_HOST", "",
		"GAVRAN_DB_HOSTS", "MySQL=127.0.0.1:3306, PostgreSQL=postgres://127.0.0.200:5432?source=127.0.0.200",
	)), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if s := c.DBHosts[1]; s.Host != "127.0.0.200" || s.Port != 5432 || s.Source != netip.MustParseAddr("127.0.0.200") {
		t.Errorf("source = %+v", s)
	}
	if s := c.DBHosts[0]; s.Source.IsValid() {
		t.Errorf("no source asked: %+v", s)
	}
	for _, v := range []string{"x=db?source=nope", "x=db?from=127.0.0.2", "x=db?source=127.0.0.2&source=127.0.0.3", "x=db?"} {
		if _, err := Load(env(with("GAVRAN_DB_MODE", "list", "GAVRAN_DB_HOST", "", "GAVRAN_DB_HOSTS", v)), publicLookup); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
}

func TestEmbedSecret(t *testing.T) {
	c, err := Load(env(with("GAVRAN_EMBED_SECRET", strings.Repeat("e", 32))), publicLookup)
	if err != nil || c.EmbedSecret != strings.Repeat("e", 32) {
		t.Fatalf("embed secret: %v %v", c, err)
	}
	for _, bad := range []map[string]string{
		with("GAVRAN_EMBED_SECRET", "short"),
		// a panel names a configured server; a typed host has no place here
		with("GAVRAN_DB_MODE", "any", "GAVRAN_DB_HOST", "", "GAVRAN_EMBED_SECRET", strings.Repeat("e", 32)),
	} {
		if _, err := Load(env(bad), publicLookup); err == nil || !strings.Contains(err.Error(), "GAVRAN_EMBED_SECRET") {
			t.Errorf("accepted %v: %v", bad, err)
		}
	}
}

func TestEmbedFrom(t *testing.T) {
	c, err := Load(env(with("GAVRAN_EMBED_SECRET", strings.Repeat("e", 32), "GAVRAN_EMBED_FROM", "172.20.0.5/32, 10.0.0.0/8")), publicLookup)
	if err != nil || len(c.EmbedFrom) != 2 || c.EmbedFrom[0] != netip.MustParsePrefix("172.20.0.5/32") {
		t.Fatalf("%v %v", c.EmbedFrom, err)
	}
	for _, bad := range []map[string]string{
		with("GAVRAN_EMBED_SECRET", strings.Repeat("e", 32), "GAVRAN_EMBED_FROM", "nonsense"),
		with("GAVRAN_EMBED_FROM", "172.20.0.5/32"),
	} {
		if _, err := Load(env(bad), publicLookup); err == nil || !strings.Contains(err.Error(), "GAVRAN_EMBED_FROM") {
			t.Errorf("accepted %v: %v", bad, err)
		}
	}
}
