// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"errors"
	"strings"
	"testing"
)

func TestCreateDatabaseSQL(t *testing.T) {
	cases := []struct {
		name, coll, want string
	}{
		{"shop", "", "CREATE DATABASE `shop`"},
		{"shop", "utf8mb4_unicode_ci", "CREATE DATABASE `shop` COLLATE utf8mb4_unicode_ci"},
		{"we`ird name", "", "CREATE DATABASE `we``ird name`"},
		{"ћирилица", "", "CREATE DATABASE `ћирилица`"},
	}
	for _, tc := range cases {
		got, err := CreateDatabaseSQL(tc.name, tc.coll)
		if err != nil || got != tc.want {
			t.Errorf("%q %q: %q %v", tc.name, tc.coll, got, err)
		}
	}
	for _, bad := range [][2]string{{"", ""}, {"x", "utf8; DROP DATABASE y"}, {strings.Repeat("a", 65), ""}, {"trailing ", ""}, {"nul\x00", ""}} {
		if _, err := CreateDatabaseSQL(bad[0], bad[1]); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q %q accepted", bad[0], bad[1])
		}
	}
}

func TestDropDatabaseSQL(t *testing.T) {
	got, err := DropDatabaseSQL("a`b")
	if err != nil || got != "DROP DATABASE `a``b`" {
		t.Errorf("%q %v", got, err)
	}
}

func TestValidName(t *testing.T) {
	if !ValidName(strings.Repeat("ж", 64)) || ValidName(strings.Repeat("ж", 65)) {
		t.Error("length counts characters, not bytes")
	}
}
