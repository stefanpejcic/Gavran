// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef"

func claims(now time.Time) SSOClaims {
	return SSOClaims{User: "panel-user-7", Databases: []string{"alice_shop", "alice_blog"}, Expires: now.Add(30 * time.Second).Unix(), Nonce: "nonce-0123456789ab", Lang: "sr-Latn", Theme: "dark"}
}

func verifier(now time.Time) *SSOVerifier {
	v := NewSSOVerifier(secret)
	v.now = func() time.Time { return now }
	return v
}

func TestSSORoundTrip(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := claims(now)
	got, err := verifier(now).Verify(SignSSO(secret, c))
	if err != nil {
		t.Fatal(err)
	}
	if got.User != c.User || strings.Join(got.Databases, ",") != "alice_shop,alice_blog" || got.Expires != c.Expires || got.Lang != "sr-Latn" || got.Theme != "dark" {
		t.Errorf("got %+v", got)
	}
}

func TestSSOPayloadFormat(t *testing.T) {
	// host apps build this by hand, so the format is part of the contract
	now := time.Unix(1_800_000_000, 0)
	tok := SignSSO(secret, claims(now))
	p, _, _ := strings.Cut(tok, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(p)
	if string(raw) != "panel-user-7|alice_shop,alice_blog|1800000030|nonce-0123456789ab|sr-Latn|dark" {
		t.Errorf("payload %q", raw)
	}
}

func TestSSOReplay(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	v := verifier(now)
	tok := SignSSO(secret, claims(now))
	if _, err := v.Verify(tok); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(tok); !errors.Is(err, ErrSSOReplay) {
		t.Fatalf("replay err = %v", err)
	}
}

func TestSSOForgetsExpiredNonces(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	v := verifier(now)
	_, _ = v.Verify(SignSSO(secret, claims(now)))
	now = now.Add(2 * time.Minute)
	v.now = func() time.Time { return now }
	c := claims(now)
	c.Nonce = "another-nonce-0123"
	_, _ = v.Verify(SignSSO(secret, c))
	if n := v.seenCount(); n != 1 {
		t.Errorf("seen = %d", n)
	}
}

func TestSSORejects(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	mod := func(f func(*SSOClaims)) string {
		c := claims(now)
		f(&c)
		return SignSSO(secret, c)
	}
	valid := SignSSO(secret, claims(now))
	p, sig, _ := strings.Cut(valid, ".")
	cases := map[string]struct {
		token string
		want  error
	}{
		"wrong secret":    {SignSSO(strings.Repeat("x", 32), claims(now)), ErrSSOInvalid},
		"tampered":        {base64.RawURLEncoding.EncodeToString([]byte("root|mysql|1800000030|nonce-0123456789ab||")) + "." + sig, ErrSSOInvalid},
		"no dot":          {p, ErrSSOInvalid},
		"garbage":         {"!!.!!", ErrSSOInvalid},
		"expired":         {mod(func(c *SSOClaims) { c.Expires = now.Add(-time.Second).Unix() }), ErrSSOExpired},
		"ttl too long":    {mod(func(c *SSOClaims) { c.Expires = now.Add(10 * time.Minute).Unix() }), ErrSSOInvalid},
		"short nonce":     {mod(func(c *SSOClaims) { c.Nonce = "short" }), ErrSSOInvalid},
		"no user":         {mod(func(c *SSOClaims) { c.User = "" }), ErrSSOInvalid},
		"no databases":    {mod(func(c *SSOClaims) { c.Databases = nil }), ErrSSOInvalid},
		"empty database":  {mod(func(c *SSOClaims) { c.Databases = []string{"a", ""} }), ErrSSOInvalid},
		"long database":   {mod(func(c *SSOClaims) { c.Databases = []string{strings.Repeat("d", 65)} }), ErrSSOInvalid},
		"trailing space":  {mod(func(c *SSOClaims) { c.Databases = []string{"db "} }), ErrSSOInvalid},
		"system database": {mod(func(c *SSOClaims) { c.Databases = []string{"mysql"} }), ErrSSOInvalid},
		"schema database": {mod(func(c *SSOClaims) { c.Databases = []string{"INFORMATION_SCHEMA"} }), ErrSSOInvalid},
		"control char":    {mod(func(c *SSOClaims) { c.Databases = []string{"a\x00b"} }), ErrSSOInvalid},
		"bad lang":        {mod(func(c *SSOClaims) { c.Lang = "xx" }), ErrSSOInvalid},
		"bad theme":       {mod(func(c *SSOClaims) { c.Theme = "pink" }), ErrSSOInvalid},
		"too many fields": {base64.RawURLEncoding.EncodeToString([]byte("u|d|1|n|l|t|x")) + "." + base64.RawURLEncoding.EncodeToString(mac(secret, "u|d|1|n|l|t|x")), ErrSSOInvalid},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := verifier(now).Verify(tc.token); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSSODeduplicatesDatabases(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := claims(now)
	c.Databases = []string{"a", "b", "a"}
	got, err := verifier(now).Verify(SignSSO(secret, c))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Databases, ",") != "a,b" {
		t.Errorf("databases %v", got.Databases)
	}
}
