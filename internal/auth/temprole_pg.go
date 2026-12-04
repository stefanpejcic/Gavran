// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// On PostgreSQL a temporary SSO role becomes a member of the role that owns the listed databases and
// takes on that role at login, so it works with the owner's privileges and what it creates belongs
// to the owner. Membership reaches everything the owner owns, so the token must list all of the
// owner's databases, and they must share one owner.

// ErrSSOScope means the databases of a token cannot be reached without reaching others too.
var ErrSSOScope = errors.New("auth: the databases must share one owner that owns no others")

// ssoOwner finds the one role that owns all of dbs and checks that it owns no database beyond them.
func ssoOwner(ctx context.Context, conn *sql.Conn, dbs []string) (string, error) {
	if len(dbs) == 0 {
		return "", ErrSSOScope
	}
	rows, err := conn.QueryContext(ctx, `SELECT DISTINCT pg_get_userbyid(datdba) FROM pg_database WHERE datname = ANY($1::text[])`, pgTextArray(dbs))
	if err != nil {
		return "", err
	}
	var owners []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			_ = rows.Close()
			return "", err
		}
		owners = append(owners, o)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(owners) != 1 {
		return "", ErrSSOScope
	}
	var found, others int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE datname = ANY($1::text[])), count(*) FILTER (WHERE NOT datname = ANY($1::text[]))
		FROM pg_database WHERE pg_get_userbyid(datdba) = $2`, pgTextArray(dbs), owners[0]).Scan(&found, &others); err != nil {
		return "", err
	}
	if found != len(dbs) || others > 0 {
		return "", ErrSSOScope
	}
	return owners[0], nil
}

// pgTextArray writes a text[] literal, each element quoted.
func pgTextArray(items []string) string {
	b := []byte{'{'}
	for i, s := range items {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, '"')
		for _, r := range []byte(s) {
			if r == '"' || r == '\\' {
				b = append(b, '\\')
			}
			b = append(b, r)
		}
		b = append(b, '"')
	}
	return string(append(b, '}'))
}

// CreateTempRolePG makes a temporary login role for dbs that acts as their owner, valid until exp.
func CreateTempRolePG(ctx context.Context, admin *sql.DB, dbs []string, exp time.Time) (user, password string, err error) {
	conn, err := admin.Conn(ctx)
	if err != nil {
		return "", "", err
	}
	defer conn.Close()
	owner, err := ssoOwner(ctx, conn, dbs)
	if err != nil {
		return "", "", err
	}
	user, password = TempUserName(exp), tempPassword()
	r := dialect.QuoteIdentPG(user)
	stmts := []string{
		"CREATE ROLE " + r + " WITH LOGIN PASSWORD " + dialect.QuotePG(password) + " CONNECTION LIMIT " + strconv.Itoa(tempMaxConnections) +
			" VALID UNTIL " + dialect.QuotePG(exp.UTC().Format(time.RFC3339)),
		"GRANT " + dialect.QuoteIdentPG(owner) + " TO " + r,
		"ALTER ROLE " + r + " SET role = " + dialect.QuotePG(owner),
	}
	for i, s := range stmts {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			if i > 0 {
				_, _ = conn.ExecContext(context.WithoutCancel(ctx), "DROP ROLE IF EXISTS "+r)
			}
			return "", "", fmt.Errorf("create temporary role: %w", err)
		}
	}
	return user, password, nil
}

// DropTempRolePG removes a temporary role; it owns nothing, since it worked as the owner.
func DropTempRolePG(ctx context.Context, admin *sql.DB, user string) error {
	if _, ok := ParseTempUser(user); !ok {
		return errors.New("auth: not a temporary user")
	}
	_, err := admin.ExecContext(ctx, "DROP ROLE IF EXISTS "+dialect.QuoteIdentPG(user))
	return err
}

// SweepTempRolesPG drops every temporary role whose encoded expiry has passed.
func SweepTempRolesPG(ctx context.Context, admin *sql.DB, now time.Time) (int, error) {
	rows, err := admin.QueryContext(ctx, `SELECT rolname FROM pg_roles WHERE rolname LIKE 'gv\_%'`)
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
		if err := DropTempRolePG(ctx, admin, u); err != nil {
			errs = append(errs, err)
		}
	}
	return len(expired), errors.Join(errs...)
}
