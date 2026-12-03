// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"errors"
	"testing"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

func TestShowStatement(t *testing.T) {
	my := func(v string) dialect.Server { return dialect.ParseServer(v, "MySQL Community Server") }
	maria := func(v string) dialect.Server {
		return dialect.ParseServer(v+"-MariaDB", "mariadb.org binary distribution")
	}
	cases := []struct {
		srv  dialect.Server
		what string
		want string
	}{
		{my("8.4.3"), "primary", "SHOW BINARY LOG STATUS"},
		{my("8.0.40"), "primary", "SHOW MASTER STATUS"},
		{maria("11.4.2"), "primary", "SHOW MASTER STATUS"},
		{my("8.0.40"), "replica", "SHOW REPLICA STATUS"},
		{my("8.0.20"), "replica", "SHOW SLAVE STATUS"},
		{maria("10.4.30"), "replica", "SHOW SLAVE STATUS"},
		{maria("10.11.6"), "replica", "SHOW REPLICA STATUS"},
		{my("8.4.3"), "processes", "SHOW FULL PROCESSLIST"},
	}
	for _, tc := range cases {
		if got, err := ShowStatement(tc.srv, tc.what); err != nil || got != tc.want {
			t.Errorf("%s %s = %q, %v; want %q", tc.srv.Version, tc.what, got, err, tc.want)
		}
	}
	if _, err := ShowStatement(my("8.4.3"), "grants; DROP"); !errors.Is(err, ErrUnknownListing) {
		t.Errorf("unknown listing error = %v", err)
	}
}
