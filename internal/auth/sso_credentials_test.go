// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func credsAt(now time.Time) CredentialClaims {
	return CredentialClaims{Server: "alice", User: "root", Password: "p'w\"", Database: "shop", Expires: now.Add(30 * time.Second).Unix(), Nonce: strings.Repeat("n", 16), Lang: "sr-Latn"}
}

func TestCredentialsRoundTrip(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	v := NewSSOVerifier(strings.Repeat("s", 32))
	v.now = func() time.Time { return now }
	tok, err := SealSSO(strings.Repeat("s", 32), credsAt(now))
	if err != nil || !strings.HasPrefix(tok, CredentialsPrefix) {
		t.Fatal(tok, err)
	}
	if strings.Contains(tok, "root") {
		t.Error("token shows the login in the clear")
	}
	c, err := v.VerifyCredentials(tok)
	if err != nil || c.User != "root" || c.Password != `p'w"` || c.Server != "alice" || c.Database != "shop" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := v.VerifyCredentials(tok); !errors.Is(err, ErrSSOReplay) {
		t.Errorf("replay %v", err)
	}
}

func TestCredentialsRejected(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	secret := strings.Repeat("s", 32)
	v := NewSSOVerifier(secret)
	v.now = func() time.Time { return now }
	seal := func(c CredentialClaims, key string) string {
		tok, _ := SealSSO(key, c)
		return tok
	}
	long := credsAt(now)
	long.Expires = now.Add(10 * time.Minute).Unix()
	old := credsAt(now)
	old.Expires = now.Add(-time.Second).Unix()
	noUser := credsAt(now)
	noUser.User = ""
	sysDB := credsAt(now)
	sysDB.Database = "mysql"
	shortNonce := credsAt(now)
	shortNonce.Nonce = "x"
	good := seal(credsAt(now), secret)
	cases := map[string]struct {
		tok  string
		want error
	}{
		"wrong key":      {seal(credsAt(now), strings.Repeat("o", 32)), ErrSSOInvalid},
		"too long":       {seal(long, secret), ErrSSOInvalid},
		"expired":        {seal(old, secret), ErrSSOExpired},
		"no user":        {seal(noUser, secret), ErrSSOInvalid},
		"system db":      {seal(sysDB, secret), ErrSSOInvalid},
		"short nonce":    {seal(shortNonce, secret), ErrSSOInvalid},
		"no prefix":      {strings.TrimPrefix(good, CredentialsPrefix), ErrSSOInvalid},
		"tampered":       {good[:len(good)-2] + "AA", ErrSSOInvalid},
		"truncated":      {CredentialsPrefix + "AAAA", ErrSSOInvalid},
		"v1 token given": {SignSSO(secret, SSOClaims{User: "u", Databases: []string{"d"}, Expires: now.Add(time.Minute).Unix(), Nonce: strings.Repeat("n", 16)}), ErrSSOInvalid},
	}
	for name, tc := range cases {
		if _, err := v.VerifyCredentials(tc.tok); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
