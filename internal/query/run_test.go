// SPDX-License-Identifier: GPL-3.0-or-later

package query

import "testing"

func TestFirstKeyword(t *testing.T) {
	for q, want := range map[string]string{
		"select 1":                    "SELECT",
		"  -- c\n# d\n/* x */ SHOW x": "SHOW",
		"/*!40101 SET NAMES utf8 */":  "SET",
		"(SELECT 1) UNION (SELECT 2)": "(",
		"with t as (select 1) select": "WITH",
		"":                            "",
	} {
		if got := firstKeyword(q); got != want {
			t.Errorf("%q: %q", q, got)
		}
	}
}

func TestReturnsRows(t *testing.T) {
	for q, want := range map[string]bool{
		"SELECT 1": true, "explain select 1": true, "SHOW TABLES": true, "desc t": true, "CALL p()": true,
		"INSERT INTO t VALUES (1)": false, "UPDATE t SET a=1": false, "CREATE TABLE t (a int)": false, "SET @a = 1": false, "USE x": false,
	} {
		if got := ReturnsRows(q); got != want {
			t.Errorf("%q: %v", q, got)
		}
	}
}

func TestDestructive(t *testing.T) {
	for q, want := range map[string]bool{
		"DROP TABLE t":                    true,
		"truncate t":                      true,
		"DELETE FROM t":                   true,
		"DELETE FROM t WHERE id = 1":      false,
		"UPDATE t SET a = 'WHERE'":        true,
		"UPDATE t SET a = 1 where id = 2": false,
		"DELETE FROM `where`":             true,
		"SELECT * FROM t":                 false,
		"/* x */ drop database shop":      true,
		"INSERT INTO t SELECT * FROM u":   false,
	} {
		if got := Destructive(q); got != want {
			t.Errorf("%q: %v", q, got)
		}
	}
}

func TestEncode(t *testing.T) {
	if c, ok := encode("BLOB", make([]byte, 100)).(BinaryCell); !ok || c.Size != 100 || len(c.Hex) != 128 {
		t.Errorf("blob %v", c)
	}
	if encode("VARCHAR", nil) != nil {
		t.Error("NULL")
	}
	if encode("BIGINT", []byte("18446744073709551615")) != "18446744073709551615" {
		t.Error("bigint")
	}
	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'a'
	}
	if c, ok := encode("TEXT", long).(TextCell); !ok || c.Length != 5000 || len(c.Text) != textPreview {
		t.Errorf("text %v", ok)
	}
}
