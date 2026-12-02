// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

var key = bytes.Repeat([]byte{7}, 32)

func TestSessionRoundTrip(t *testing.T) {
	c, err := NewCodec(key)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	s := Session{Server: "Main", User: "alice", Password: "p|w", Temp: true, CSRF: "tok", Expires: now.Add(time.Hour).Unix()}
	v, err := c.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(v, "alice") || strings.Contains(v, "p|w") {
		t.Fatal("cookie value leaks plaintext")
	}
	got, err := c.Decode(v, now)
	if err != nil {
		t.Fatal(err)
	}
	if got != s {
		t.Errorf("got %+v", got)
	}
}

func TestSessionRejects(t *testing.T) {
	c, _ := NewCodec(key)
	other, _ := NewCodec(bytes.Repeat([]byte{8}, 32))
	now := time.Unix(1_800_000_000, 0)
	ok := Session{Server: "s", User: "a", CSRF: "t", Expires: now.Add(time.Minute).Unix()}
	valid, _ := c.Encode(ok)
	expired, _ := c.Encode(Session{Server: "s", User: "a", CSRF: "t", Expires: now.Add(-time.Second).Unix()})
	noUser, _ := c.Encode(Session{Server: "s", CSRF: "t", Expires: now.Add(time.Minute).Unix()})
	foreign, _ := other.Encode(ok)
	tampered := valid[:len(valid)-2] + "AA"

	for name, v := range map[string]string{"expired": expired, "no user": noUser, "other key": foreign, "tampered": tampered, "garbage": "!!", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Decode(v, now); !errors.Is(err, ErrInvalidSession) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestNewCodecKeyLength(t *testing.T) {
	if _, err := NewCodec([]byte("short")); err == nil {
		t.Fatal("expected error")
	}
}

func TestRandomToken(t *testing.T) {
	a, b := RandomToken(), RandomToken()
	if len(a) < 32 || a == b {
		t.Errorf("tokens %q %q", a, b)
	}
}
