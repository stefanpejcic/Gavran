// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// a rowSource hands over an import file one row at a time: values by column name, as text or nil for NULL,
// with the line (or row) number for messages. It answers io.EOF after the last row.
type rowSource interface {
	next() (map[string]any, int, error)
}

// blank is an empty spreadsheet cell: NULL where the column takes it, otherwise left to the column default.
type blank struct{}

type csvSource struct {
	r      *csv.Reader
	header []string
	line   int
}

func newCSVSource(r io.Reader) (rowSource, error) {
	cr := csv.NewReader(r)
	cr.ReuseRecord = true
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err != nil {
		return nil, &Failure{Statement: 1, Line: 1, Message: "missing header row"}
	}
	names := make([]string, len(header))
	for i, h := range header {
		names[i] = strings.TrimPrefix(strings.TrimSpace(h), "\xef\xbb\xbf")
	}
	return &csvSource{r: cr, header: names, line: 1}, nil
}

func (s *csvSource) next() (map[string]any, int, error) {
	s.line++
	rec, err := s.r.Read()
	if err != nil {
		return nil, s.line, err
	}
	if len(rec) != len(s.header) {
		return nil, s.line, fmt.Errorf("expected %d fields, found %d", len(s.header), len(rec))
	}
	values := make(map[string]any, len(rec))
	for i, v := range rec {
		if v == NullCSV {
			values[s.header[i]] = nil
		} else {
			values[s.header[i]] = v
		}
	}
	return values, s.line, nil
}

// jsonSource reads an array of objects, one per row, as Gavran's JSON export writes it.
type jsonSource struct {
	d   *json.Decoder
	row int
	end bool
}

func newJSONSource(r io.Reader) (rowSource, error) {
	d := json.NewDecoder(r)
	d.UseNumber()
	tok, err := d.Token()
	if err != nil || tok != json.Delim('[') {
		return nil, errors.New("the file must hold an array of objects, one per row")
	}
	return &jsonSource{d: d}, nil
}

func (s *jsonSource) next() (map[string]any, int, error) {
	if s.end {
		return nil, s.row, io.EOF
	}
	if !s.d.More() {
		if _, err := s.d.Token(); err != nil {
			return nil, s.row + 1, err
		}
		s.end = true
		return nil, s.row, io.EOF
	}
	s.row++
	var obj map[string]json.RawMessage
	if err := s.d.Decode(&obj); err != nil {
		return nil, s.row, fmt.Errorf("row %d is not an object: %w", s.row, err)
	}
	values := make(map[string]any, len(obj))
	for k, raw := range obj {
		v, err := jsonValue(raw)
		if err != nil {
			return nil, s.row, err
		}
		values[k] = v
	}
	return values, s.row, nil
}

// jsonValue turns one JSON value into column text: strings as they are, true and false as 1 and 0,
// objects and arrays as JSON text for JSON columns.
func jsonValue(raw json.RawMessage) (any, error) {
	t := bytes.TrimSpace(raw)
	switch {
	case len(t) == 0:
		return nil, errors.New("empty value")
	case string(t) == "null":
		return nil, nil
	case string(t) == "true":
		return "1", nil
	case string(t) == "false":
		return "0", nil
	case t[0] == '"':
		var s string
		err := json.Unmarshal(t, &s)
		return s, err
	}
	return string(t), nil
}

// xlsxSource reads the first sheet of a workbook; the first row names the columns.
type xlsxSource struct {
	d        *xml.Decoder
	shared   []string
	dates    map[int]bool
	date1904 bool
	header   map[int]string
}

// XLSXMaxImport caps the memory a workbook may take: XLSX keeps its index at the end, so it is read whole.
const XLSXMaxImport = 64 << 20

func newXLSXSource(r io.Reader, limit int64) (rowSource, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("a workbook can be at most %d MB", limit>>20)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("the file is not an Excel workbook")
	}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	sheet, date1904, err := firstSheet(files)
	if err != nil {
		return nil, err
	}
	s := &xlsxSource{date1904: date1904}
	if s.shared, err = sharedStrings(files["xl/sharedStrings.xml"]); err != nil {
		return nil, err
	}
	if s.dates, err = dateStyles(files["xl/styles.xml"]); err != nil {
		return nil, err
	}
	f, ok := files[sheet]
	if !ok {
		return nil, fmt.Errorf("the workbook has no sheet at %s", sheet)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	s.d = xml.NewDecoder(rc)
	cells, _, err := s.row()
	if errors.Is(err, io.EOF) {
		return nil, &Failure{Statement: 1, Line: 1, Message: "missing header row"}
	}
	if err != nil {
		return nil, err
	}
	s.header = map[int]string{}
	for i, v := range cells {
		if t, ok := v.(string); ok && strings.TrimSpace(t) != "" {
			s.header[i] = strings.TrimSpace(t)
		}
	}
	return s, nil
}

func readPart(f *zip.File, v any) error {
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return xml.NewDecoder(rc).Decode(v)
}

// firstSheet follows the workbook to the part holding its first sheet.
func firstSheet(files map[string]*zip.File) (string, bool, error) {
	var wb struct {
		Pr struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if files["xl/workbook.xml"] == nil {
		return "", false, errors.New("the file is not an Excel workbook")
	}
	if err := readPart(files["xl/workbook.xml"], &wb); err != nil {
		return "", false, err
	}
	if len(wb.Sheets) == 0 {
		return "", false, errors.New("the workbook has no sheets")
	}
	var rels struct {
		List []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := readPart(files["xl/_rels/workbook.xml.rels"], &rels); err != nil {
		return "", false, err
	}
	date1904 := wb.Pr.Date1904 == "1" || wb.Pr.Date1904 == "true"
	for _, r := range rels.List {
		if r.ID != wb.Sheets[0].ID {
			continue
		}
		if strings.HasPrefix(r.Target, "/") {
			return strings.TrimPrefix(r.Target, "/"), date1904, nil
		}
		return path.Join("xl", r.Target), date1904, nil
	}
	return "xl/worksheets/sheet1.xml", date1904, nil
}

// textRuns is a cell or shared string whose text may come in rich-text runs.
type textRuns struct {
	T    string   `xml:"t"`
	Runs []string `xml:"r>t"`
}

func (t textRuns) String() string { return t.T + strings.Join(t.Runs, "") }

func sharedStrings(f *zip.File) ([]string, error) {
	var sst struct {
		Items []textRuns `xml:"si"`
	}
	if err := readPart(f, &sst); err != nil {
		return nil, err
	}
	out := make([]string, len(sst.Items))
	for i, it := range sst.Items {
		out[i] = it.String()
	}
	return out, nil
}

// the built-in number formats that show a date or time
var builtinDates = map[int]bool{14: true, 15: true, 16: true, 17: true, 18: true, 19: true, 20: true, 21: true, 22: true, 45: true, 46: true, 47: true}

// a custom format shows a date when it has date or time letters outside quotes and brackets
var quotedOrBracketed = regexp.MustCompile(`"[^"]*"|\[[^\]]*\]|\\.`)

// dateStyles finds the cell styles whose number format is a date, by style index.
func dateStyles(f *zip.File) (map[int]bool, error) {
	var st struct {
		Formats []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Xfs []struct {
			Format int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if err := readPart(f, &st); err != nil {
		return nil, err
	}
	custom := map[int]bool{}
	for _, nf := range st.Formats {
		code := strings.ToLower(quotedOrBracketed.ReplaceAllString(nf.Code, ""))
		custom[nf.ID] = strings.ContainsAny(code, "dmyhs")
	}
	out := map[int]bool{}
	for i, x := range st.Xfs {
		out[i] = builtinDates[x.Format] || custom[x.Format]
	}
	return out, nil
}

// serialDate writes a spreadsheet date number as MySQL date or datetime text. The 1900 system counts
// a 29 February 1900 that never was, so days before it are one off.
func serialDate(v float64, date1904 bool) string {
	days, frac := math.Modf(v)
	secs := int64(math.Round(frac * 86400))
	clock := time.Unix(secs, 0).UTC().Format("15:04:05")
	if !date1904 && days == 0 {
		return clock
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if days < 60 {
		base = base.AddDate(0, 0, 1)
	}
	d := base.AddDate(0, 0, int(days)).Format("2006-01-02")
	if secs == 0 {
		return d
	}
	return d + " " + clock
}

// column turns a cell reference such as AB12 into a zero-based column number.
func column(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
	}
	return n - 1
}

type xlsxCell struct {
	Ref    string   `xml:"r,attr"`
	Type   string   `xml:"t,attr"`
	Style  int      `xml:"s,attr"`
	V      string   `xml:"v"`
	Inline textRuns `xml:"is"`
}

// row reads the next row element: its cells by column number, and the row number.
func (s *xlsxSource) row() (map[int]any, int, error) {
	for {
		tok, err := s.d.Token()
		if err != nil {
			return nil, 0, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "row" {
			continue
		}
		var r struct {
			N     int        `xml:"r,attr"`
			Cells []xlsxCell `xml:"c"`
		}
		if err := s.d.DecodeElement(&r, &se); err != nil {
			return nil, 0, err
		}
		out := map[int]any{}
		for i, c := range r.Cells {
			col := i
			if c.Ref != "" {
				col = column(c.Ref)
			}
			out[col] = s.value(c)
		}
		return out, r.N, nil
	}
}

func (s *xlsxSource) value(c xlsxCell) any {
	switch c.Type {
	case "s":
		i, err := strconv.Atoi(c.V)
		if err != nil || i < 0 || i >= len(s.shared) {
			return blank{}
		}
		return s.shared[i]
	case "inlineStr":
		return c.Inline.String()
	case "str", "e":
		return c.V
	case "b":
		if c.V == "1" {
			return "1"
		}
		return "0"
	}
	if c.V == "" {
		return blank{}
	}
	f, err := strconv.ParseFloat(c.V, 64)
	if err != nil {
		return c.V
	}
	if s.dates[c.Style] {
		return serialDate(f, s.date1904)
	}
	// the shortest text that reads back as the same number, so 0.1 stays 0.1
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func (s *xlsxSource) next() (map[string]any, int, error) {
	for {
		cells, n, err := s.row()
		if err != nil {
			return nil, n, err
		}
		values := make(map[string]any, len(s.header))
		empty := true
		for col, name := range s.header {
			v, ok := cells[col]
			if !ok {
				v = blank{}
			}
			if v != (blank{}) {
				empty = false
			}
			values[name] = v
		}
		// rows a spreadsheet keeps only for their formatting carry no data
		if !empty {
			return values, n, nil
		}
	}
}
