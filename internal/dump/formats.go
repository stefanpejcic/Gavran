// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"archive/zip"
	"bufio"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/stefanpejcic/gavran/internal/schema"
)

// textOf is a cell as text for formats without types: bytes as 0x hex and BIT as binary digits, like CSV.
func textOf(c schema.Column, b []byte) string {
	switch c.Kind {
	case "binary":
		return "0x" + hex.EncodeToString(b)
	case "bit":
		return csvCell(c, b)
	}
	return string(b)
}

// jsonSink writes an array with one object per row. Numbers stay numbers and JSON columns stay JSON;
// NULL is null.
type jsonSink struct {
	w     *bufio.Writer
	keys  [][]byte
	count int
}

func (s *jsonSink) header(cols []schema.Column) error {
	s.keys = make([][]byte, len(cols))
	for i, c := range cols {
		k, _ := json.Marshal(c.Name)
		s.keys[i] = k
	}
	_, err := s.w.WriteString("[")
	return err
}

func (s *jsonSink) row(cols []schema.Column, raw []sql.RawBytes) error {
	if s.count > 0 {
		_ = s.w.WriteByte(',')
	}
	s.count++
	_, _ = s.w.WriteString("\n{")
	for i, b := range raw {
		if i > 0 {
			_ = s.w.WriteByte(',')
		}
		_, _ = s.w.Write(s.keys[i])
		_ = s.w.WriteByte(':')
		switch {
		case b == nil:
			_, _ = s.w.WriteString("null")
		case cols[i].Kind == "number" && json.Valid(b):
			_, _ = s.w.Write(b)
		case cols[i].Kind == "json" && json.Valid(b):
			_, _ = s.w.Write(b)
		default:
			v, _ := json.Marshal(textOf(cols[i], b))
			_, _ = s.w.Write(v)
		}
	}
	_, err := s.w.WriteString("}")
	return err
}

func (s *jsonSink) close() error {
	_, _ = s.w.WriteString("\n]\n")
	return s.w.Flush()
}

// markdownSink writes a pipe table; pipes are escaped and line breaks become <br>.
type markdownSink struct {
	w *bufio.Writer
}

var mdEscape = strings.NewReplacer(`\`, `\\`, "|", `\|`, "\r\n", "<br>", "\n", "<br>", "\r", "<br>")

func (s *markdownSink) line(cells []string) error {
	_, _ = s.w.WriteString("|")
	for _, c := range cells {
		_, _ = s.w.WriteString(" " + c + " |")
	}
	_, err := s.w.WriteString("\n")
	return err
}

func (s *markdownSink) header(cols []schema.Column) error {
	names := make([]string, len(cols))
	rule := make([]string, len(cols))
	for i, c := range cols {
		names[i] = mdEscape.Replace(c.Name)
		rule[i] = "---"
		if c.Kind == "number" {
			rule[i] = "---:"
		}
	}
	if err := s.line(names); err != nil {
		return err
	}
	return s.line(rule)
}

func (s *markdownSink) row(cols []schema.Column, raw []sql.RawBytes) error {
	cells := make([]string, len(raw))
	for i, b := range raw {
		if b == nil {
			cells[i] = "*NULL*"
			continue
		}
		cells[i] = mdEscape.Replace(textOf(cols[i], b))
	}
	return s.line(cells)
}

func (s *markdownSink) close() error { return s.w.Flush() }

// XLSXMaxRows is the most rows a worksheet holds, header included.
const XLSXMaxRows = 1 << 20

// xlsxSink streams a one-sheet workbook. Text goes in as inline strings, which a spreadsheet
// never reads as a formula; numbers go in as numbers when they survive as one.
type xlsxSink struct {
	z     *zip.Writer
	w     *bufio.Writer
	sheet string
	rows  int
	cut   bool
	err   error
}

func newXLSXSink(out io.Writer, table string) *xlsxSink {
	return &xlsxSink{z: zip.NewWriter(out), sheet: sheetName(table)}
}

// sheetName fits a table name to the rules for sheet names: 31 characters, none of []:*?/\.
func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	if s == "" {
		s = "Sheet1"
	}
	return s
}

func xmlText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r != 0xFFFE && r != 0xFFFF && (r < 0xD800 || r > 0xDFFF):
			b.WriteRune(r)
		default:
			// characters XML cannot hold are dropped rather than breaking the file
		}
	}
	return b.String()
}

func (s *xlsxSink) file(name, body string) {
	if s.err != nil {
		return
	}
	f, err := s.z.Create(name)
	if err == nil {
		_, err = io.WriteString(f, body)
	}
	s.err = err
}

func (s *xlsxSink) header(cols []schema.Column) error {
	s.file("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+"\n"+
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`+
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
		`<Default Extension="xml" ContentType="application/xml"/>`+
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`+
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+
		`</Types>`)
	s.file("_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+"\n"+
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>`+
		`</Relationships>`)
	s.file("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+"\n"+
		`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
		`<sheets><sheet name="`+xmlText(s.sheet)+`" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	s.file("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+"\n"+
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>`+
		`</Relationships>`)
	if s.err != nil {
		return s.err
	}
	f, err := s.z.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return err
	}
	s.w = bufio.NewWriterSize(f, 64<<10)
	_, _ = s.w.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = c.Name
	}
	return s.writeRow(names, nil)
}

func (s *xlsxSink) writeRow(text []string, numeric []bool) error {
	s.rows++
	_, _ = fmt.Fprintf(s.w, `<row r="%d">`, s.rows)
	for i, v := range text {
		if numeric != nil && numeric[i] {
			_, _ = s.w.WriteString(`<c t="n"><v>` + v + `</v></c>`)
			continue
		}
		if v == "" {
			_, _ = s.w.WriteString(`<c/>`)
			continue
		}
		_, _ = s.w.WriteString(`<c t="inlineStr"><is><t xml:space="preserve">` + xmlText(v) + `</t></is></c>`)
	}
	_, err := s.w.WriteString("</row>")
	return err
}

func (s *xlsxSink) row(cols []schema.Column, raw []sql.RawBytes) error {
	if s.rows >= XLSXMaxRows-1 {
		// a sheet holds no more, so the rest is left out and the last row says so
		s.cut = true
		return nil
	}
	text := make([]string, len(raw))
	numeric := make([]bool, len(raw))
	for i, b := range raw {
		if b == nil {
			continue
		}
		v := textOf(cols[i], b)
		if cols[i].Kind == "number" {
			numeric[i] = fitsSpreadsheet(v)
		}
		text[i] = v
	}
	return s.writeRow(text, numeric)
}

// fitsSpreadsheet tells whether a number survives as one: a spreadsheet keeps 15 significant
// digits, so a longer number, such as a BIGINT id, stays text and keeps every digit.
func fitsSpreadsheet(v string) bool {
	if _, err := strconv.ParseFloat(v, 64); err != nil {
		return false
	}
	mant, _, _ := strings.Cut(strings.ToLower(v), "e")
	mant = strings.TrimLeft(mant, "+-")
	if i := strings.IndexByte(mant, '.'); i >= 0 {
		mant = mant[:i] + strings.TrimRight(mant[i+1:], "0")
	}
	return len(strings.TrimLeft(mant, "0")) <= 15
}

func (s *xlsxSink) close() error {
	if s.cut {
		_ = s.writeRow([]string{fmt.Sprintf("More rows than a sheet holds: only the first %d were written.", XLSXMaxRows-2)}, nil)
	}
	_, _ = s.w.WriteString("</sheetData></worksheet>")
	if err := s.w.Flush(); err != nil {
		return err
	}
	return s.z.Close()
}
