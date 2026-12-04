// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Temporary SSO users are named gv_<expiry base36>_<random>, so any replica can sweep them without shared state.
const (
	tempPrefix    = "gv_"
	tempRandomLen = 12
	tempAlphabet  = "abcdefghijklmnopqrstuvwxyz0123456789"
	// a runaway client cannot exhaust the server's connections
	tempMaxConnections = 10
)

var tempNameRe = regexp.MustCompile(`^gv_([0-9a-z]{1,13})_[0-9a-z]{12}$`)

// randomString draws uniformly from alphabet, skipping bytes that would bias the modulo.
func randomString(n int, alphabet string) string {
	limit := 256 - 256%len(alphabet)
	out := make([]byte, 0, n)
	buf := make([]byte, 2*n)
	for len(out) < n {
		_, _ = rand.Read(buf)
		for _, c := range buf {
			if int(c) < limit && len(out) < n {
				out = append(out, alphabet[int(c)%len(alphabet)])
			}
		}
	}
	return string(out)
}

// TempUserName returns a fresh temporary user name that encodes its expiry.
func TempUserName(exp time.Time) string {
	return tempPrefix + strconv.FormatInt(exp.Unix(), 36) + "_" + randomString(tempRandomLen, tempAlphabet)
}

// ParseTempUser reads the expiry back from a temporary user name.
func ParseTempUser(name string) (time.Time, bool) {
	m := tempNameRe.FindStringSubmatch(name)
	if m == nil {
		return time.Time{}, false
	}
	n, err := strconv.ParseInt(m[1], 36, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(n, 0), true
}

func tempPassword() string {
	return randomString(32, tempAlphabet+"ABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,255}$`)

// safeHost keeps the host MySQL sees Gavran connect from, or falls back to any host.
func safeHost(h string) string {
	if hostRe.MatchString(h) {
		return h
	}
	return "%"
}

func account(user, host string) string {
	return dialect.QuoteString(user) + "@" + dialect.QuoteString(host)
}

func grantStatements(user, host, grants string, dbs []string) []string {
	out := make([]string, 0, len(dbs))
	for _, db := range dbs {
		out = append(out, "GRANT "+grants+" ON "+dialect.GrantDatabase(db)+".* TO "+account(user, host))
	}
	return out
}

// CreateTempUser makes a user limited to dbs with grants, using the SSO admin connection; MySQL enforces the scope.
func CreateTempUser(ctx context.Context, admin *sql.DB, dbs []string, grants string, exp time.Time) (user, password string, err error) {
	conn, err := admin.Conn(ctx)
	if err != nil {
		return "", "", err
	}
	defer conn.Close()

	var seen string
	if err := conn.QueryRowContext(ctx, "SELECT SUBSTRING_INDEX(USER(), '@', -1)").Scan(&seen); err != nil {
		return "", "", err
	}
	host := safeHost(seen)
	user, password = TempUserName(exp), tempPassword()

	//nolint:gosec // the name, host and password are generated here and quoted
	create := "CREATE USER " + account(user, host) + " IDENTIFIED BY " + dialect.QuoteString(password) +
		" WITH MAX_USER_CONNECTIONS " + strconv.Itoa(tempMaxConnections)
	if _, err := conn.ExecContext(ctx, create); err != nil {
		return "", "", fmt.Errorf("create temporary user: %w", err)
	}
	for _, stmt := range grantStatements(user, host, grants, dbs) {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			_, _ = conn.ExecContext(context.WithoutCancel(ctx), "DROP USER IF EXISTS "+account(user, host))
			return "", "", fmt.Errorf("grant temporary user: %w", err)
		}
	}
	return user, password, nil
}

// DropTempUser removes a temporary user from every host it was created for.
func DropTempUser(ctx context.Context, admin *sql.DB, user string) error {
	if _, ok := ParseTempUser(user); !ok {
		return errors.New("auth: not a temporary user")
	}
	rows, err := admin.QueryContext(ctx, "SELECT Host FROM mysql.user WHERE User = ?", user)
	if err != nil {
		return err
	}
	var hosts []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			_ = rows.Close()
			return err
		}
		hosts = append(hosts, h)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, h := range hosts {
		if _, err := admin.ExecContext(ctx, "DROP USER IF EXISTS "+account(user, safeHost(h))); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SweepTempUsers drops every temporary user whose encoded expiry has passed.
func SweepTempUsers(ctx context.Context, admin *sql.DB, now time.Time) (int, error) {
	rows, err := admin.QueryContext(ctx, "SELECT User FROM mysql.user WHERE User LIKE ?", dialect.EscapeLike(tempPrefix)+"%")
	if err != nil {
		return 0, err
	}
	var expired []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if exp, ok := ParseTempUser(u); ok && !now.Before(exp) && !slices.Contains(expired, u) {
			expired = append(expired, u)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var errs []error
	for _, u := range expired {
		if err := DropTempUser(ctx, admin, u); err != nil {
			errs = append(errs, err)
		}
	}
	return len(expired), errors.Join(errs...)
}

// TempUsers creates and drops temporary users through the SSO admin account.
type TempUsers struct {
	// Admin returns the SSO admin connection; it never runs user SQL.
	Admin  func(ctx context.Context) (*sql.DB, error)
	Grants string
	// Postgres makes temporary roles that act as the databases' owner; Grants does not apply
	Postgres bool
}

// Create makes a temporary user for dbs that expires at exp.
func (m *TempUsers) Create(ctx context.Context, dbs []string, exp time.Time) (string, string, error) {
	admin, err := m.Admin(ctx)
	if err != nil {
		return "", "", err
	}
	if m.Postgres {
		return CreateTempRolePG(ctx, admin, dbs, exp)
	}
	return CreateTempUser(ctx, admin, dbs, m.Grants, exp)
}

// Drop removes a temporary user.
func (m *TempUsers) Drop(ctx context.Context, user string) error {
	admin, err := m.Admin(ctx)
	if err != nil {
		return err
	}
	if m.Postgres {
		return DropTempRolePG(ctx, admin, user)
	}
	return DropTempUser(ctx, admin, user)
}

// Sweep drops expired temporary users.
func (m *TempUsers) Sweep(ctx context.Context, now time.Time) (int, error) {
	admin, err := m.Admin(ctx)
	if err != nil {
		return 0, err
	}
	if m.Postgres {
		return SweepTempRolesPG(ctx, admin, now)
	}
	return SweepTempUsers(ctx, admin, now)
}
