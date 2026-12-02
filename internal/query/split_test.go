// SPDX-License-Identifier: GPL-3.0-or-later

package query

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func splitAll(t *testing.T, s string) []Statement {
	t.Helper()
	sp := NewSplitter(strings.NewReader(s))
	var out []Statement
	for {
		st, err := sp.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, st)
	}
}

func sqls(sts []Statement) []string {
	out := []string{}
	for _, s := range sts {
		out = append(out, s.SQL)
	}
	return out
}

func TestSplit(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"simple", "SELECT 1; SELECT 2;", []string{"SELECT 1", "SELECT 2"}},
		{"no trailing semicolon", "SELECT 1;\nSELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{"empty statements", ";;  ;\n", nil},
		{"semicolon in strings", `SELECT 'a;b', "c;d", ` + "`e;f`" + `; SELECT 2`, []string{`SELECT 'a;b', "c;d", ` + "`e;f`", "SELECT 2"}},
		{"escaped quotes", `SELECT 'it\'s;', 'a''b;c', "x\"y;"; SELECT 3`, []string{`SELECT 'it\'s;', 'a''b;c', "x\"y;"`, "SELECT 3"}},
		{"backslash before quote end", `SELECT 'a\\'; SELECT 4`, []string{`SELECT 'a\\'`, "SELECT 4"}},
		{"doubled backtick", "SELECT `a``;b`; SELECT 5", []string{"SELECT `a``;b`", "SELECT 5"}},
		{"line comments", "-- first; not a statement\nSELECT 1; # hash; comment\nSELECT 2", []string{"-- first; not a statement\nSELECT 1", "# hash; comment\nSELECT 2"}},
		{"double dash needs space", "SELECT 1--1;SELECT 2", []string{"SELECT 1--1", "SELECT 2"}},
		{"block comment", "SELECT /* ; */ 1; /* only a comment */", []string{"SELECT /* ; */ 1"}},
		{"conditional comment kept", "/*!40101 SET NAMES utf8mb4 */;\nSELECT 1;", []string{"/*!40101 SET NAMES utf8mb4 */", "SELECT 1"}},
		{"delimiter", "DELIMITER $$\nCREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END$$\nDELIMITER ;\nCALL p();",
			[]string{"CREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END", "CALL p()"}},
		{"delimiter lowercase and double slash", "delimiter //\nCREATE TRIGGER t BEFORE INSERT ON x FOR EACH ROW BEGIN SET NEW.a = 1; END //\ndelimiter ;\nSELECT 1",
			[]string{"CREATE TRIGGER t BEFORE INSERT ON x FOR EACH ROW BEGIN SET NEW.a = 1; END", "SELECT 1"}},
		{"unicode", "SELECT 'ћирилица; 🐦'; SELECT 2", []string{"SELECT 'ћирилица; 🐦'", "SELECT 2"}},
		{"crlf", "SELECT 1;\r\nSELECT 2;\r\n", []string{"SELECT 1", "SELECT 2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sqls(splitAll(t, tc.in))
			if tc.want == nil {
				tc.want = []string{}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestSplitLines(t *testing.T) {
	sts := splitAll(t, "SELECT 1;\n\n-- c\nSELECT\n2;\nSELECT 3")
	lines := []int{}
	for _, s := range sts {
		lines = append(lines, s.Line)
	}
	if !reflect.DeepEqual(lines, []int{1, 4, 6}) {
		t.Errorf("lines %v", lines)
	}
}

func TestSplitUnterminated(t *testing.T) {
	got := sqls(splitAll(t, "SELECT 'open; SELECT 2"))
	if !reflect.DeepEqual(got, []string{"SELECT 'open; SELECT 2"}) {
		t.Errorf("%q", got)
	}
}

func TestSplitLarge(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20000; i++ {
		b.WriteString("INSERT INTO t VALUES (1,'x;y');\n")
	}
	if n := len(splitAll(t, b.String())); n != 20000 {
		t.Errorf("got %d statements", n)
	}
}

func TestSplitMaxStatement(t *testing.T) {
	sp := NewSplitter(strings.NewReader("SELECT '" + strings.Repeat("x", 100) + "';"))
	sp.MaxStatement = 50
	if _, err := sp.Next(); !errors.Is(err, ErrStatementTooLarge) {
		t.Errorf("err %v", err)
	}
}
