// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import "github.com/stefanpejcic/gavran/internal/schema"

// RevokeSQL takes back one line of SHOW GRANTS as a whole. The privilege and object text is the
// server's own, already quoted by it; the account is quoted here.
func RevokeSQL(a Account, g schema.GrantLine) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	if !g.Revocable {
		return "", bad("this line cannot be revoked")
	}
	if g.Roles {
		return "REVOKE " + g.Privileges + " FROM " + a.SQL(), nil
	}
	privs := g.Privileges
	if g.GrantOption {
		privs += ", GRANT OPTION"
	}
	return "REVOKE " + privs + " ON " + g.On + " FROM " + a.SQL(), nil
}
