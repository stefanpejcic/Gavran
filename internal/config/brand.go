// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Logo is an image file the admin supplied, read once at startup.
type Logo struct {
	Data []byte
	Type string
}

// Brand is the admin's own name, logo and accent colour; empty values keep Gavran's.
type Brand struct {
	Name   string
	Accent string
	Logo   Logo
	// LogoDark replaces Logo on dark surfaces
	LogoDark Logo
	// Icon is the icon in the browser tab
	Icon Logo
}

const maxLogo = 512 << 10

var (
	accentRe  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	logoTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".svg": "image/svg+xml", ".webp": "image/webp", ".ico": "image/x-icon"}
)

func loadBrand(get func(string, string) string, bad func(string, string, ...any)) Brand {
	b := Brand{Name: get("GAVRAN_BRAND_NAME", "Gavran")}
	if len(b.Name) > 64 || strings.ContainsFunc(b.Name, unicode.IsControl) {
		bad("GAVRAN_BRAND_NAME", "must be at most 64 printable characters")
	}
	if v := get("GAVRAN_BRAND_ACCENT", ""); v != "" {
		if !accentRe.MatchString(v) {
			bad("GAVRAN_BRAND_ACCENT", "must be a colour like #2563eb")
		}
		b.Accent = strings.ToLower(v)
	}
	b.Logo = loadLogo(get, bad, "GAVRAN_BRAND_LOGO")
	b.LogoDark = loadLogo(get, bad, "GAVRAN_BRAND_LOGO_DARK")
	b.Icon = loadLogo(get, bad, "GAVRAN_BRAND_ICON")
	if get("GAVRAN_BRAND_LOGO_DARK", "") != "" && get("GAVRAN_BRAND_LOGO", "") == "" {
		bad("GAVRAN_BRAND_LOGO", "required when GAVRAN_BRAND_LOGO_DARK is set")
	}
	return b
}

func loadLogo(get func(string, string) string, bad func(string, string, ...any), name string) Logo {
	path := get(name, "")
	if path == "" {
		return Logo{}
	}
	ct, ok := logoTypes[strings.ToLower(filepath.Ext(path))]
	if !ok {
		bad(name, "must be a .png, .jpg, .svg, .webp or .ico file")
		return Logo{}
	}
	data, err := os.ReadFile(path) //nolint:gosec // the admin names the file
	switch {
	case err != nil:
		bad(name, "%v", err)
	case len(data) == 0:
		bad(name, "the file is empty")
	case len(data) > maxLogo:
		bad(name, "must be at most %d KB", maxLogo>>10)
	default:
		return Logo{Data: data, Type: ct}
	}
	return Logo{}
}
