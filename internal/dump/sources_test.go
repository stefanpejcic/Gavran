// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

// readAll drains a source into rows, failing the test on any error but the end.
func readAll(t *testing.T, s rowSource) ([]map[string]any, []int) {
	t.Helper()
	var rows []map[string]any
	var lines []int
	for {
		v, line, err := s.next()
		if errors.Is(err, io.EOF) {
			return rows, lines
		}
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, v)
		lines = append(lines, line)
	}
}

func TestJSONSource(t *testing.T) {
	s, err := newJSONSource(strings.NewReader(`[
		{"id": 1, "name": "Ana", "city": null, "doc": {"k": [1, 2]}, "ok": true, "big": 18446744073709551615},
		{"id": 2.5, "name": "it's \"quoted\"", "ok": false}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	rows, lines := readAll(t, s)
	want := []map[string]any{
		{"id": "1", "name": "Ana", "city": nil, "doc": `{"k": [1, 2]}`, "ok": "1", "big": "18446744073709551615"},
		{"id": "2.5", "name": `it's "quoted"`, "ok": "0"},
	}
	if !reflect.DeepEqual(rows, want) || !reflect.DeepEqual(lines, []int{1, 2}) {
		t.Errorf("rows %v lines %v", rows, lines)
	}

	// what Gavran's own JSON export writes comes back as the same rows
	again, err := newJSONSource(bytes.NewReader(render(t, "json", fmtRows)))
	if err != nil {
		t.Fatal(err)
	}
	if rows, _ := readAll(t, again); len(rows) != 2 || rows[0]["name|x"] != "a|b\nc <&>" || rows[0]["doc"] != `{"k":[1,2]}` || rows[1]["name|x"] != nil {
		t.Errorf("round trip %v", rows)
	}

	for _, bad := range []string{`{"id":1}`, `[1, 2]`, `[{"id":1}`, `nope`} {
		s, err := newJSONSource(strings.NewReader(bad))
		if err == nil {
			_, _, err = s.next()
			for err == nil {
				_, _, err = s.next()
			}
			if errors.Is(err, io.EOF) {
				err = nil
			}
		}
		if err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// workbook zips the given parts into an XLSX file.
func workbook(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range parts {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestXLSXSource(t *testing.T) {
	// a file the way a spreadsheet application saves it: shared strings, styles with dates, sparse cells
	file := workbook(t, map[string]string{
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
			<sheets><sheet name="People" sheetId="7" r:id="rId3"/><sheet name="Other" sheetId="8" r:id="rId4"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
			<Relationship Id="rId4" Target="worksheets/sheet2.xml"/><Relationship Id="rId3" Target="/xl/worksheets/people.xml"/></Relationships>`,
		"xl/sharedStrings.xml": `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>id</t></si><si><t>name</t></si><si><t>born</t></si><si><t>seen</t></si><si><t>ok</t></si>
			<si><r><t>Ana </t></r><r><t>Petrović</t></r></si><si><t xml:space="preserve"> Marko </t></si></sst>`,
		"xl/styles.xml": `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd\ hh:mm"/></numFmts>
			<cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="164"/><xf numFmtId="2"/></cellXfs></styleSheet>`,
		"xl/worksheets/people.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
			<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="E1" t="s"><v>4</v></c></row>
			<row r="2"><c r="A2"><v>1</v></c><c r="B2" t="s"><v>5</v></c><c r="C2" s="1"><v>45658</v></c><c r="D2" s="2"><v>45658.5</v></c><c r="E2" t="b"><v>1</v></c></row>
			<row r="4"><c r="A4" s="3"><v>0.10000000000000001</v></c><c r="B4" t="s"><v>6</v></c><c r="E4" t="str"><f>1=1</f><v>yes</v></c></row>
		</sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>`,
	})
	s, err := newXLSXSource(bytes.NewReader(file), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	rows, lines := readAll(t, s)
	want := []map[string]any{
		{"id": "1", "name": "Ana Petrović", "born": "2025-01-01", "seen": "2025-01-01 12:00:00", "ok": "1"},
		{"id": "0.1", "name": " Marko ", "born": blank{}, "seen": blank{}, "ok": "yes"},
	}
	if !reflect.DeepEqual(rows, want) || !reflect.DeepEqual(lines, []int{2, 4}) {
		t.Errorf("rows %#v\nlines %v", rows, lines)
	}

	// what Gavran's own XLSX export writes comes back as the same rows
	again, err := newXLSXSource(bytes.NewReader(render(t, "xlsx", fmtRows)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if rows, _ := readAll(t, again); len(rows) != 2 || rows[0]["name|x"] != "a|b\nc <&>" || rows[0]["big"] != "18446744073709551615" || rows[0]["id"] != "1" || rows[1]["name|x"] != (blank{}) {
		t.Errorf("round trip %#v", rows)
	}

	if _, err := newXLSXSource(strings.NewReader("not a zip"), 1<<20); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := newXLSXSource(bytes.NewReader(file), 100); err == nil {
		t.Error("over the size limit accepted")
	}
}

func TestXLSXSerialDates(t *testing.T) {
	for _, tc := range []struct {
		v    float64
		want string
	}{{1, "1900-01-01"}, {59, "1900-02-28"}, {61, "1900-03-01"}, {45658, "2025-01-01"}, {45658.75, "2025-01-01 18:00:00"}, {0.5, "12:00:00"}} {
		if got := serialDate(tc.v, false); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.v, got, tc.want)
		}
	}
	if got := serialDate(0, true); got != "1904-01-01" {
		t.Errorf("1904 system: %s", got)
	}
}
