// SPDX-License-Identifier: GPL-3.0-or-later

// Package auth handles the encrypted session cookie and SSO tokens.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// ErrInvalidSession covers missing, tampered and expired cookies alike.
var ErrInvalidSession = errors.New("auth: invalid session")

var sessionAAD = []byte("gavran-session-v1")

// Session is everything Gavran knows about a logged-in user; MySQL itself holds the rest.
type Session struct {
	// Server is a configured server name, or host:port in any mode.
	Server   string `json:"s"`
	User     string `json:"u"`
	Password string `json:"p,omitempty"`
	// Temp marks an SSO temporary user, dropped on logout.
	Temp bool `json:"t,omitempty"`
	// Database is the PostgreSQL database to connect to first, for roles that may not open postgres
	Database string `json:"d,omitempty"`
	CSRF     string `json:"c"`
	Expires  int64  `json:"x"`
}

// RandomToken returns 32 random bytes, URL-safe base64.
func RandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Codec seals sessions with AES-256-GCM.
type Codec struct {
	aead cipher.AEAD
}

// NewCodec builds a codec from a 32-byte key.
func NewCodec(key []byte) (*Codec, error) {
	if len(key) != 32 {
		return nil, errors.New("auth: session key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Codec{aead: aead}, nil
}

// Encode returns the cookie value for s.
func (c *Codec) Encode(s Session) (string, error) {
	plain, err := json.Marshal(s) //nolint:gosec // sealed with AES-GCM below, never stored in clear
	if err != nil {
		return "", err
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(c.aead.Seal(nonce, nonce, plain, sessionAAD)), nil
}

// Decode opens a cookie value and rejects it once expired.
func (c *Codec) Decode(v string, now time.Time) (Session, error) {
	var s Session
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(raw) < c.aead.NonceSize() {
		return s, ErrInvalidSession
	}
	n := c.aead.NonceSize()
	plain, err := c.aead.Open(nil, raw[:n], raw[n:], sessionAAD)
	if err != nil {
		return s, ErrInvalidSession
	}
	if err := json.Unmarshal(plain, &s); err != nil || s.User == "" || s.Server == "" || s.CSRF == "" || now.Unix() >= s.Expires {
		return Session{}, ErrInvalidSession
	}
	return s, nil
}
