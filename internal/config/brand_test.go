// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrand(t *testing.T) {
	dir := t.TempDir()
	file := func(name string, size int) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	logo, dark := file("logo.svg", 10), file("dark.png", 10)
	c, err := Load(env(with("GAVRAN_BRAND_NAME", "Host DB", "GAVRAN_BRAND_ACCENT", "#FF6600", "GAVRAN_BRAND_LOGO", logo, "GAVRAN_BRAND_LOGO_DARK", dark)), publicLookup)
	if err != nil {
		t.Fatal(err)
	}
	if b := c.Brand; b.Name != "Host DB" || b.Accent != "#ff6600" || b.Logo.Type != "image/svg+xml" || b.LogoDark.Type != "image/png" || len(b.LogoDark.Data) != 10 {
		t.Fatalf("%+v", b)
	}
	d, err := Load(env(base()), publicLookup)
	if err != nil || d.Brand.Name != "Gavran" || d.Brand.Logo.Data != nil || d.Brand.Accent != "" {
		t.Fatalf("defaults: %v %+v", err, d)
	}
	for name, kv := range map[string][]string{
		"accent":       {"GAVRAN_BRAND_ACCENT", "orange"},
		"name control": {"GAVRAN_BRAND_NAME", "a\nb"},
		"name long":    {"GAVRAN_BRAND_NAME", strings.Repeat("x", 65)},
		"logo missing": {"GAVRAN_BRAND_LOGO", filepath.Join(dir, "nope.png")},
		"logo big":     {"GAVRAN_BRAND_LOGO", file("big.png", maxLogo+1)},
		"logo empty":   {"GAVRAN_BRAND_LOGO", file("empty.png", 0)},
		"logo type":    {"GAVRAN_BRAND_LOGO", file("logo.txt", 10)},
		"dark alone":   {"GAVRAN_BRAND_LOGO_DARK", dark},
	} {
		if _, err := Load(env(with(kv...)), publicLookup); err == nil || !strings.Contains(err.Error(), "GAVRAN_BRAND_") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
