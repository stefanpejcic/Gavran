// SPDX-License-Identifier: GPL-3.0-or-later

package query

import (
	"reflect"
	"strings"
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

func TestSplitterPGStreamsLikeSplitPG(t *testing.T) {
	for _, in := range []string{
		"SELECT 1;\nSELECT 'it''s; here', \"a;b\" FROM t; -- a comment; with a semicolon\nSELECT 'back\\slash;';\nSELECT E'it\\'s; escaped';\n" +
			"CREATE FUNCTION f() RETURNS int LANGUAGE plpgsql AS $$\nBEGIN\n  RETURN 1;\nEND $$;\nDO $body$ BEGIN PERFORM 1; END $body$;\n" +
			"/* outer /* nested; */ still comment; */ SELECT $1::int;\nSELECT #comment is not one;\n   ;  \nSELECT 'last'",
		"-- only a comment\n/* and this */",
		"SELECT 1 /* inside; */ + 2; SELECT $a$ $$ ; $a$;\n\n\nINSERT INTO t VALUES ('x\ny');",
	} {
		want := SplitPG(in)
		var got []Statement
		sp := NewSplitterPG(strings.NewReader(in))
		for {
			st, err := sp.Next()
			if err != nil {
				break
			}
			got = append(got, st)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q:\n got %+v\nwant %+v", in, got, want)
		}
	}
}
