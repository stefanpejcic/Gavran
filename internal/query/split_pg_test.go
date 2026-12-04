// SPDX-License-Identifier: GPL-3.0-or-later

package query

import (
	"reflect"
	"testing"
)

func TestSplitPG(t *testing.T) {
	in := "SELECT 1;\n" +
		"SELECT 'it''s; here', \"a;b\" FROM t; -- a comment; with a semicolon\n" +
		"SELECT 'back\\slash;';\n" +
		"SELECT E'it\\'s; escaped';\n" +
		"CREATE FUNCTION f() RETURNS int LANGUAGE plpgsql AS $$\nBEGIN\n  RETURN 1;\nEND $$;\n" +
		"DO $body$ BEGIN PERFORM 1; END $body$;\n" +
		"/* outer /* nested; */ still comment; */ SELECT $1::int;\n" +
		"SELECT #comment is not one;\n" +
		"   ;  \n" +
		"SELECT 'last'"
	got := SplitPG(in)
	want := []Statement{
		{SQL: "SELECT 1", Line: 1},
		{SQL: `SELECT 'it''s; here', "a;b" FROM t`, Line: 2},
		{SQL: `SELECT 'back\slash;'`, Line: 3},
		{SQL: `SELECT E'it\'s; escaped'`, Line: 4},
		{SQL: "CREATE FUNCTION f() RETURNS int LANGUAGE plpgsql AS $$\nBEGIN\n  RETURN 1;\nEND $$", Line: 5},
		{SQL: "DO $body$ BEGIN PERFORM 1; END $body$", Line: 9},
		{SQL: "SELECT $1::int", Line: 10},
		{SQL: "SELECT #comment is not one", Line: 11},
		{SQL: "SELECT 'last'", Line: 13},
	}
	if !reflect.DeepEqual(got, want) {
		for i := range got {
			t.Logf("%d %q line %d", i, got[i].SQL, got[i].Line)
		}
		t.Errorf("got %d statements, want %d", len(got), len(want))
	}
	if len(SplitPG("-- only a comment\n/* and this */")) != 0 {
		t.Error("comments alone are no statement")
	}
}

func TestReturnsRowsPG(t *testing.T) {
	for q, want := range map[string]bool{
		"SELECT 1":                              true,
		"TABLE customers":                       true,
		"VALUES (1), (2)":                       true,
		"INSERT INTO t VALUES (1) RETURNING id": true,
		"insert into t values ('returning') ":   false,
		"UPDATE t SET a = 1":                    false,
		"WITH x AS (SELECT 1) SELECT * FROM x":  true,
		"SHOW search_path":                      true,
		"EXPLAIN ANALYZE SELECT 1":              true,
		"CREATE TABLE t (id int)":               false,
	} {
		if got := ReturnsRowsPG(q); got != want {
			t.Errorf("%q: %v", q, got)
		}
	}
}
