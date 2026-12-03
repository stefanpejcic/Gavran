// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"bytes"
	"compress/gzip"
	"io"
	"testing"

	"github.com/stefanpejcic/gavran/internal/schema"
)

func TestLiteral(t *testing.T) {
	for _, tc := range []struct {
		kind string
		in   []byte
		want string
	}{
		{"number", nil, "NULL"},
		{"number", []byte("18446744073709551615"), "18446744073709551615"},
		{"binary", []byte{0, 0xff}, "0x00ff"},
		{"binary", []byte{}, "''"},
		{"text", []byte("it's \\ \n \x00 \x1a"), `'it\'s \\ \n \0 \Z'`},
		{"date", []byte("0000-00-00"), "'0000-00-00'"},
	} {
		if got := Literal(tc.kind, tc.in); got != tc.want {
			t.Errorf("%s %q: %s", tc.kind, tc.in, got)
		}
	}
}

func TestStripDefiner(t *testing.T) {
	in := "CREATE ALGORITHM=UNDEFINED DEFINER=`root`@`%` SQL SECURITY DEFINER VIEW `v` AS select 1"
	if got := stripDefiner(in); got != "CREATE ALGORITHM=UNDEFINED SQL SECURITY DEFINER VIEW `v` AS select 1" {
		t.Errorf("%s", got)
	}
	if got := stripDefiner("CREATE DEFINER=`a`@`localhost` TRIGGER t"); got != "CREATE TRIGGER t" {
		t.Errorf("%s", got)
	}
}

func TestCSVCells(t *testing.T) {
	for _, tc := range []struct {
		kind string
		in   []byte
		want string
	}{
		{"text", nil, `\N`},
		{"text", []byte("=1+1"), "'=1+1"},
		{"text", []byte("@cmd"), "'@cmd"},
		{"number", []byte("-5"), "-5"},
		{"text", []byte("-x"), "'-x"},
		{"binary", []byte{0xca, 0xfe}, "0xcafe"},
		{"bit", []byte{0x02, 0xaa}, "1010101010"},
		{"bit", []byte{0}, "0"},
	} {
		if got := csvCell(schema.Column{Kind: tc.kind}, tc.in); got != tc.want {
			t.Errorf("%s %q: %q", tc.kind, tc.in, got)
		}
	}
}

func TestDecompress(t *testing.T) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write([]byte("SELECT 1;"))
	_ = z.Close()
	for _, in := range [][]byte{b.Bytes(), []byte("SELECT 1;")} {
		r, err := Decompress(bytes.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(r)
		if string(got) != "SELECT 1;" {
			t.Errorf("%q", got)
		}
	}
}

func TestUnqualify(t *testing.T) {
	for in, want := range map[string]string{
		"CREATE TRIGGER `d`.`t` BEFORE INSERT ON `d`.`x` FOR EACH ROW SET NEW.a = (SELECT 1 FROM `d`.`y`)": "CREATE TRIGGER `t` BEFORE INSERT ON `x` FOR EACH ROW SET NEW.a = (SELECT 1 FROM `d`.`y`)",
		"CREATE PROCEDURE `d`.`p`(IN `d` int) SELECT 1":                                                    "CREATE PROCEDURE `p`(IN `d` int) SELECT 1",
		"CREATE EVENT `d`.`e` ON SCHEDULE EVERY 1 DAY DO DELETE FROM `d`.`x`":                              "CREATE EVENT `e` ON SCHEDULE EVERY 1 DAY DO DELETE FROM `d`.`x`",
		"CREATE TRIGGER `t` BEFORE INSERT ON `x` FOR EACH ROW SET @a = 1":                                  "CREATE TRIGGER `t` BEFORE INSERT ON `x` FOR EACH ROW SET @a = 1",
	} {
		if got := unqualify(in, "d"); got != want {
			t.Errorf("unqualify(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}
