// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTempUserName(t *testing.T) {
	exp := time.Unix(1_800_000_000, 0)
	a, b := TempUserName(exp), TempUserName(exp)
	if a == b || !strings.HasPrefix(a, "gv_") || len(a) > 32 {
		t.Fatalf("names %q %q", a, b)
	}
	got, ok := ParseTempUser(a)
	if !ok || !got.Equal(exp) {
		t.Errorf("parse %q = %v %v", a, got, ok)
	}
}

func TestParseTempUserRejects(t *testing.T) {
	for _, s := range []string{"alice", "gv_", "gv_xyz", "gv__abc", "gv_!!_abcdefabcdef", "gv_tqs0kw_ABCDEFABCDEF", "gv_tqs0kw_abc", "gvx_tqs0kw_abcdefabcdef", "gv_tqs0kw_abcdefabcdef_x"} {
		if _, ok := ParseTempUser(s); ok {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestTempPassword(t *testing.T) {
	p := tempPassword()
	if len(p) != 32 || strings.ContainsAny(p, `'"\`) {
		t.Errorf("password %q", p)
	}
}

func TestSafeHost(t *testing.T) {
	for in, want := range map[string]string{
		"10.88.0.5":                  "10.88.0.5",
		"gavran.dns.podman":          "gavran.dns.podman",
		"fd00::5":                    "fd00::5",
		"":                           "%",
		"evil'host":                  "%",
		`back\slash`:                 "%",
		strings.Repeat("h", 300):     "%",
		"localhost":                  "localhost",
		"host_with-dash.example.com": "host_with-dash.example.com",
	} {
		if got := safeHost(in); got != want {
			t.Errorf("safeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGrantStatements(t *testing.T) {
	got := grantStatements("gv_a_b", "10.0.0.1", "SELECT, INSERT", []string{"shop", "alice_db", "we`ird"})
	want := []string{
		"GRANT SELECT, INSERT ON `shop`.* TO 'gv_a_b'@'10.0.0.1'",
		"GRANT SELECT, INSERT ON `alice\\_db`.* TO 'gv_a_b'@'10.0.0.1'",
		"GRANT SELECT, INSERT ON `we``ird`.* TO 'gv_a_b'@'10.0.0.1'",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}
