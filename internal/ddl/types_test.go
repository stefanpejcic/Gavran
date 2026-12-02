// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"errors"
	"testing"
)

func TestNormalizeType(t *testing.T) {
	ok := map[string]string{
		"INT":                          "int",
		"int unsigned":                 "int unsigned",
		"BIGINT(20) UNSIGNED ZEROFILL": "bigint(20) unsigned zerofill",
		"varchar( 255 )":               "varchar(255)",
		"decimal(65, 30)":              "decimal(65,30)",
		"enum('a','b c','it''s')":      `enum('a','b c','it\'s')`,
		`set('x', 'y\'z')`:             `set('x','y\'z')`,
		"double precision":             "double precision",
		"datetime(6)":                  "datetime(6)",
		"json":                         "json",
		"point":                        "point",
		"tinyint(1)":                   "tinyint(1)",
	}
	for in, want := range ok {
		got, err := NormalizeType(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{
		"", "nope", "int; DROP TABLE x", "varchar(10) DEFAULT 1", "varchar(abc)", "enum(a,b)", "enum()", "enum",
		"varchar(10", "int(1,2,3)", "int unsigned)", "varchar(99999999999)", "enum('a') unsigned x", "enum('open",
	} {
		if _, err := NormalizeType(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q accepted", in)
		}
	}
}
