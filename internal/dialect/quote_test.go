// SPDX-License-Identifier: GPL-3.0-or-later

package dialect

import "testing"

func TestQuoteIdent(t *testing.T) {
	for in, want := range map[string]string{
		"orders":             "`orders`",
		"select":             "`select`",
		"back`tick":          "`back``tick`",
		"``":                 "``````",
		"ћирилица":           "`ћирилица`",
		"has space.and dot":  "`has space.and dot`",
		"x`; DROP TABLE y--": "`x``; DROP TABLE y--`",
	} {
		if got := QuoteIdent(in); got != want {
			t.Errorf("QuoteIdent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQuoteString(t *testing.T) {
	for in, want := range map[string]string{
		"abc":       "'abc'",
		"it's":      `'it\'s'`,
		`back\`:     `'back\\'`,
		"nul\x00":   `'nul\0'`,
		"line\nend": `'line\nend'`,
		"cr\r":      `'cr\r'`,
		"z\x1a":     `'z\Z'`,
		`"q"`:       `'\"q\"'`,
	} {
		if got := QuoteString(in); got != want {
			t.Errorf("QuoteString(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestGrantDatabase(t *testing.T) {
	for in, want := range map[string]string{
		"shop":       "`shop`",
		"alice_shop": "`alice\\_shop`",
		"100%":       "`100\\%`",
		"a`b_c":      "`a``b\\_c`",
		`back\slash`: "`back\\\\slash`",
	} {
		if got := GrantDatabase(in); got != want {
			t.Errorf("GrantDatabase(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := EscapeLike(`gv_a%b\c`); got != `gv\_a\%b\\c` {
		t.Errorf("EscapeLike = %s", got)
	}
}
