// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/stefanpejcic/gavran/internal/schema"
)

var fmtCols = []schema.Column{
	{Name: "id", Kind: "number"}, {Name: "name|x", Kind: "text"}, {Name: "doc", Kind: "json"}, {Name: "b", Kind: "binary"}, {Name: "big", Kind: "number"},
}

func render(t *testing.T, format string, rows [][]sql.RawBytes) []byte {
	t.Helper()
	var out bytes.Buffer
	s, err := newSink(format, "my:table", &out)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.header(fmtCols); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if err := s.row(fmtCols, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

var fmtRows = [][]sql.RawBytes{
	{sql.RawBytes("1"), sql.RawBytes("a|b\nc <&>"), sql.RawBytes(`{"k":[1,2]}`), sql.RawBytes{0xde, 0xad}, sql.RawBytes("18446744073709551615")},
	{sql.RawBytes("2.50"), nil, nil, nil, sql.RawBytes("-3")},
}

func TestJSONExport(t *testing.T) {
	out := render(t, "json", fmtRows)
	var got []map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if len(got) != 2 || got[0]["name|x"] != "a|b\nc <&>" || got[0]["b"] != "0xdead" || got[1]["name|x"] != nil {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(string(out), `"doc":{"k":[1,2]}`) || !strings.Contains(string(out), `"big":18446744073709551615`) {
		t.Errorf("raw json and numbers kept: %s", out)
	}
	if string(render(t, "json", nil)) != "[\n]\n" {
		t.Errorf("empty table")
	}
}

func TestMarkdownExport(t *testing.T) {
	got := string(render(t, "md", fmtRows))
	want := "| id | name\\|x | doc | b | big |\n| ---: | --- | --- | --- | ---: |\n" +
		"| 1 | a\\|b<br>c <&> | {\"k\":[1,2]} | 0xdead | 18446744073709551615 |\n" +
		"| 2.50 | *NULL* | *NULL* | *NULL* | -3 |\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestXLSXExport(t *testing.T) {
	out := render(t, "xlsx", fmtRows)
	z, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		files[f.Name] = string(b)
	}
	if !strings.Contains(files["xl/workbook.xml"], `name="my_table"`) {
		t.Errorf("sheet name %s", files["xl/workbook.xml"])
	}
	sheet := files["xl/worksheets/sheet1.xml"]
	for _, want := range []string{`<c t="n"><v>1</v></c>`, `a|b` + "\n" + `c &lt;&amp;&gt;`, `<t xml:space="preserve">18446744073709551615</t>`, `<c t="n"><v>-3</v></c>`, `<row r="3">`} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %q:\n%s", want, sheet)
		}
	}
}

func TestFitsSpreadsheet(t *testing.T) {
	for v, want := range map[string]bool{"1": true, "-2.50": true, "123456789012345": true, "1234567890123456": false, "0.000001": true, "1e20": true, "abc": false, "12345678901234.50": true} {
		if got := fitsSpreadsheet(v); got != want {
			t.Errorf("fitsSpreadsheet(%q) = %v", v, got)
		}
	}
	if sheetName("a/b[c]") != "a_b_c_" || len([]rune(sheetName(strings.Repeat("ж", 40)))) != 31 {
		t.Errorf("sheet names")
	}
}
