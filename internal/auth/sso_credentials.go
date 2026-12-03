// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/stefanpejcic/gavran/internal/config"
)

// CredentialsPrefix starts every token that carries a MySQL login.
const CredentialsPrefix = "v2."

// ssoCredentialsAAD binds the ciphertext to this token format.
const ssoCredentialsAAD = "gavran-sso-credentials-v2" //nolint:gosec // a fixed label, not a secret

// CredentialClaims is what a host app sends when it, not Gavran, holds the MySQL login: the account,
// the server it lives on, and optionally the database to open first.
type CredentialClaims struct {
	Server   string `json:"server"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database,omitempty"`
	Expires  int64  `json:"exp"`
	Nonce    string `json:"nonce"`
	Lang     string `json:"lang,omitempty"`
	Theme    string `json:"theme,omitempty"`
}

func credentialsKey(secret string) []byte {
	k := sha256.Sum256([]byte("gavran-sso-v2|" + secret))
	return k[:]
}

// SealSSO encrypts claims the way a host app is expected to: AES-256-GCM with the key
// SHA-256("gavran-sso-v2|" + secret), a random 12-byte nonce before the ciphertext, and the
// additional data "gavran-sso-credentials-v2", all base64url without padding after "v2.".
func SealSSO(secret string, c CredentialClaims) (string, error) {
	block, err := aes.NewCipher(credentialsKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(c) //nolint:gosec // the password is encrypted right below
	if err != nil {
		return "", err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	return CredentialsPrefix + base64.RawURLEncoding.EncodeToString(gcm.Seal(iv, iv, plain, []byte(ssoCredentialsAAD))), nil
}

// VerifyCredentials decrypts a credentials token, checks expiry and fields, and consumes its nonce.
func (v *SSOVerifier) VerifyCredentials(token string) (CredentialClaims, error) {
	var c CredentialClaims
	raw, ok := strings.CutPrefix(token, CredentialsPrefix)
	if !ok {
		return c, ErrSSOInvalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return c, ErrSSOInvalid
	}
	block, err := aes.NewCipher(credentialsKey(v.secret))
	if err != nil {
		return c, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return c, err
	}
	if len(data) < gcm.NonceSize()+gcm.Overhead() {
		return c, ErrSSOInvalid
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], []byte(ssoCredentialsAAD))
	if err != nil {
		return c, ErrSSOInvalid
	}
	if err := json.Unmarshal(plain, &c); err != nil {
		return CredentialClaims{}, ErrSSOInvalid
	}
	if err := validateCredentials(c); err != nil {
		return CredentialClaims{}, err
	}
	if err := v.consume(c.Nonce, c.Expires); err != nil {
		return CredentialClaims{}, err
	}
	return c, nil
}

func validateCredentials(c CredentialClaims) error {
	if c.User == "" || len(c.User) > 255 || strings.ContainsFunc(c.User, unicode.IsControl) {
		return fmt.Errorf("%w: user", ErrSSOInvalid)
	}
	if len(c.Password) > 1024 || len(c.Server) > 255 || strings.ContainsFunc(c.Server, unicode.IsControl) {
		return fmt.Errorf("%w: login", ErrSSOInvalid)
	}
	if c.Database != "" && !validDatabase(c.Database) {
		return fmt.Errorf("%w: database", ErrSSOInvalid)
	}
	if len(c.Nonce) < minNonceLen {
		return fmt.Errorf("%w: nonce", ErrSSOInvalid)
	}
	if c.Lang != "" && !slices.Contains(config.Locales, c.Lang) {
		return fmt.Errorf("%w: lang", ErrSSOInvalid)
	}
	if c.Theme != "" && !slices.Contains(config.Themes, c.Theme) {
		return fmt.Errorf("%w: theme", ErrSSOInvalid)
	}
	return nil
}

// consume checks the lifetime and remembers the nonce until it expires, so a token works once.
func (v *SSOVerifier) consume(nonce string, exp int64) error {
	now := v.now()
	expAt := time.Unix(exp, 0)
	if !now.Before(expAt) {
		return ErrSSOExpired
	}
	if expAt.Sub(now) > SSOMaxTTL+ssoSkew {
		return fmt.Errorf("%w: ttl longer than %s", ErrSSOInvalid, SSOMaxTTL)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for n, e := range v.seen {
		if now.Unix() >= e {
			delete(v.seen, n)
		}
	}
	if _, used := v.seen[nonce]; used {
		return ErrSSOReplay
	}
	v.seen[nonce] = exp
	return nil
}
