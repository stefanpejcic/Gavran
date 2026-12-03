// SPDX-License-Identifier: GPL-3.0-or-later

package browse

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/stefanpejcic/gavran/internal/schema"
)

func col(name, dataType string, opts ...func(*schema.Column)) schema.Column {
	c := schema.Column{Name: name, DataType: dataType, Type: dataType, Kind: schema.Kind(dataType)}
	for _, o := range opts {
		o(&c)
	}
	return c
}

var testTable = Table{
	Database: "shop",
	Name:     "or`ders",
	Columns: []schema.Column{
		col("id", "int"),
		col("note", "text"),
		col("photo", "blob"),
		col("flags", "bit", func(c *schema.Column) { c.Type = "bit(4)" }),
		col("loc", "point"),
		col("total", "decimal", func(c *schema.Column) { c.Generated = true }),
		col("name", "varchar"),
	},
	Key: []string{"id"},
}

func TestBuildPageDefault(t *testing.T) {
	p, err := BuildPage(testTable, Request{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT `id`, LEFT(`note`, 1000), CHAR_LENGTH(`note`), SUBSTRING(`photo`, 1, 64), OCTET_LENGTH(`photo`), `flags`, ST_AsText(`loc`), `total`, `name` FROM `shop`.`or``ders` ORDER BY `id` LIMIT ? OFFSET ?"
	if p.Rows.SQL != want {
		t.Errorf("rows\n got %s\nwant %s", p.Rows.SQL, want)
	}
	if !reflect.DeepEqual(p.Rows.Args, []any{100, 0}) {
		t.Errorf("args %v", p.Rows.Args)
	}
	if p.Count.SQL != "SELECT COUNT(*) FROM `shop`.`or``ders`" {
		t.Errorf("count %s", p.Count.SQL)
	}
}

func TestBuildPageSortFilter(t *testing.T) {
	p, err := BuildPage(testTable, Request{
		Offset: 50, Limit: 5000,
		Sort: &Sort{Column: "name", Desc: true},
		Filters: []Filter{
			{Column: "name", Op: "contains", Value: "50%_off"},
			{Column: "id", Op: "ge", Value: "10"},
			{Column: "note", Op: "null"},
			{Column: "loc", Op: "starts", Value: "POINT"},
			{Column: "photo", Op: "eq", Value: "0xDEAD"},
		},
	}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	where := " WHERE `name` LIKE ? AND `id` >= ? AND `note` IS NULL AND ST_AsText(`loc`) LIKE ? AND `photo` = ?"
	if p.Count.SQL != "SELECT COUNT(*) FROM `shop`.`or``ders`"+where {
		t.Errorf("count %s", p.Count.SQL)
	}
	wantArgs := []any{`%50\%\_off%`, "10", "POINT%", []byte{0xde, 0xad}, 1000, 50}
	if !reflect.DeepEqual(p.Rows.Args, wantArgs) {
		t.Errorf("args %#v", p.Rows.Args)
	}
	if got := p.Rows.SQL[len(p.Rows.SQL)-len(" ORDER BY `name` DESC, `id` LIMIT ? OFFSET ?"):]; got != " ORDER BY `name` DESC, `id` LIMIT ? OFFSET ?" {
		t.Errorf("order %s", got)
	}
}

func TestBuildPageRejects(t *testing.T) {
	for name, req := range map[string]Request{
		"unknown filter column": {Filters: []Filter{{Column: "nope", Op: "eq"}}},
		"unknown op":            {Filters: []Filter{{Column: "id", Op: "; DROP"}}},
		"unknown sort":          {Sort: &Sort{Column: "id`; DROP"}},
		"bad hex":               {Filters: []Filter{{Column: "photo", Op: "eq", Value: "zz"}}},
	} {
		if _, err := BuildPage(testTable, req, 10); !errors.Is(err, ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBinaryKeySelectedWhole(t *testing.T) {
	tb := Table{Database: "d", Name: "t", Columns: []schema.Column{col("uuid", "binary")}, Key: []string{"uuid"}}
	p, _ := BuildPage(tb, Request{}, 10)
	if p.Rows.SQL != "SELECT `uuid` FROM `d`.`t` ORDER BY `uuid` LIMIT ? OFFSET ?" {
		t.Errorf("%s", p.Rows.SQL)
	}
}

func TestFormatBit(t *testing.T) {
	if got := formatBit(col("b", "bit", func(c *schema.Column) { c.Type = "bit(10)" }), []byte{0x02, 0xaa}); got != "1010101010" {
		t.Errorf("bit = %s", got)
	}
	if got := formatBit(col("b", "bit", func(c *schema.Column) { c.Type = "bit(4)" }), []byte{0x01}); got != "0001" {
		t.Errorf("bit = %s", got)
	}
}

func TestBuildInsert(t *testing.T) {
	q, err := BuildInsert(testTable, map[string]any{"name": "Ana's", "id": "7", "photo": "0x00ff", "flags": "1010", "loc": "POINT(1 2)", "note": nil})
	if err != nil {
		t.Fatal(err)
	}
	if q.SQL != "INSERT INTO `shop`.`or``ders` (`id`, `note`, `photo`, `flags`, `loc`, `name`) VALUES (?, ?, ?, ?, ST_GeomFromText(?), ?)" {
		t.Errorf("sql %s", q.SQL)
	}
	if !reflect.DeepEqual(q.Args, []any{"7", nil, []byte{0, 0xff}, uint64(10), "POINT(1 2)", "Ana's"}) {
		t.Errorf("args %#v", q.Args)
	}
	if d := q.Display(); d != "INSERT INTO `shop`.`or``ders` (`id`, `note`, `photo`, `flags`, `loc`, `name`) VALUES ('7', NULL, 0x00FF, 10, ST_GeomFromText('POINT(1 2)'), 'Ana\\'s')" {
		t.Errorf("display %s", d)
	}
	q, _ = BuildInsert(testTable, map[string]any{})
	if q.SQL != "INSERT INTO `shop`.`or``ders` () VALUES ()" {
		t.Errorf("empty insert %s", q.SQL)
	}
}

func TestBuildUpdateDelete(t *testing.T) {
	q, err := BuildUpdate(testTable, []any{"5"}, map[string]any{"name": "x?y", "note": nil})
	if err != nil {
		t.Fatal(err)
	}
	if q.SQL != "UPDATE `shop`.`or``ders` SET `note` = ?, `name` = ? WHERE `id` = ? LIMIT 1" || !reflect.DeepEqual(q.Args, []any{nil, "x?y", "5"}) {
		t.Errorf("update %s %#v", q.SQL, q.Args)
	}
	if d := q.Display(); d != "UPDATE `shop`.`or``ders` SET `note` = NULL, `name` = 'x?y' WHERE `id` = '5' LIMIT 1" {
		t.Errorf("display %s", d)
	}
	q, err = BuildDelete(testTable, []any{"5"})
	if err != nil || q.SQL != "DELETE FROM `shop`.`or``ders` WHERE `id` = ? LIMIT 1" {
		t.Errorf("delete %s %v", q.SQL, err)
	}
}

func TestWriteRejects(t *testing.T) {
	ro := testTable
	ro.Key = nil
	cases := map[string]error{}
	_, cases["generated column"] = BuildUpdate(testTable, []any{"1"}, map[string]any{"total": "3"})
	_, cases["unknown column"] = BuildInsert(testTable, map[string]any{"nope": "1"})
	_, cases["read-only update"] = BuildUpdate(ro, []any{"1"}, map[string]any{"name": "x"})
	_, cases["read-only delete"] = BuildDelete(ro, []any{"1"})
	_, cases["wrong key length"] = BuildDelete(testTable, []any{"1", "2"})
	_, cases["null key"] = BuildDelete(testTable, []any{nil})
	_, cases["nothing to change"] = BuildUpdate(testTable, []any{"1"}, map[string]any{})
	_, cases["bad bit"] = BuildInsert(testTable, map[string]any{"flags": "102"})
	for name, err := range cases {
		if !errors.Is(err, ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDisplayKeepsQuotedQuestionMarks(t *testing.T) {
	q := Query{SQL: "SELECT '?', `a?` FROM t WHERE x = ?", Args: []any{"v"}}
	if d := q.Display(); d != "SELECT '?', `a?` FROM t WHERE x = 'v'" {
		t.Errorf("%s", d)
	}
}

func TestBuildValue(t *testing.T) {
	q, err := BuildValue(testTable, []any{"3"}, "photo")
	if err != nil || q.SQL != "SELECT `photo` FROM `shop`.`or``ders` WHERE `id` = ? LIMIT 1" {
		t.Errorf("%s %v", q.SQL, err)
	}
	if _, err := BuildValue(testTable, []any{"3"}, "nope"); !errors.Is(err, ErrBadRequest) {
		t.Error("unknown column accepted")
	}
}

func TestYearTravelsAsNumber(t *testing.T) {
	tb := Table{Database: "d", Name: "t", Columns: []schema.Column{col("y", "year")}, Key: nil}
	q, err := BuildInsert(tb, map[string]any{"y": "0000"})
	if err != nil || !reflect.DeepEqual(q.Args, []any{0}) {
		t.Errorf("%#v %v", q.Args, err)
	}
}

func TestKeysWhere(t *testing.T) {
	w, args, err := KeysWhere(testTable, [][]any{{"1"}, {"2"}})
	if err != nil || w != "(`id` = ?) OR (`id` = ?)" || !reflect.DeepEqual(args, []any{"1", "2"}) {
		t.Errorf("%s %v %v", w, args, err)
	}
	if _, _, err := KeysWhere(testTable, nil); !errors.Is(err, ErrBadRequest) {
		t.Error("empty selection accepted")
	}
}

func TestBuildPageSearch(t *testing.T) {
	p, err := BuildPage(testTable, Request{Search: "50%", Filters: []Filter{{Column: "id", Op: "ge", Value: "10"}}}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Count.SQL, " WHERE `id` >= ? AND (") || strings.Contains(p.Count.SQL, "`photo`") || strings.Contains(p.Count.SQL, "`loc`") {
		t.Errorf("count %s", p.Count.SQL)
	}
	if !strings.Contains(p.Count.SQL, "CAST(`id` AS CHAR) LIKE ?") || !strings.Contains(p.Count.SQL, "`name` LIKE ?") {
		t.Errorf("count %s", p.Count.SQL)
	}
	if p.Count.Args[1] != `%50\%%` {
		t.Errorf("args %#v", p.Count.Args)
	}
	if c, args := SearchWhere(Table{Columns: []schema.Column{{Name: "b", Kind: "binary"}}}, "x"); c != "" || args != nil {
		t.Errorf("binary only %q %v", c, args)
	}
}

func TestReplace(t *testing.T) {
	run, shown, count, err := Replace(testTable, "name", "it's", "%x")
	if err != nil {
		t.Fatal(err)
	}
	if run.SQL != "UPDATE `shop`.`or``ders` SET `name` = REPLACE(`name`, ?, ?) WHERE `name` <> REPLACE(`name`, ?, ?)" || len(run.Args) != 4 {
		t.Errorf("run %+v", run)
	}
	if shown != "UPDATE `shop`.`or``ders` SET `name` = REPLACE(`name`, 'it\\'s', '%x') WHERE `name` <> REPLACE(`name`, 'it\\'s', '%x')" {
		t.Errorf("shown %s", shown)
	}
	if count.SQL != "SELECT COUNT(*) FROM `shop`.`or``ders` WHERE `name` <> REPLACE(`name`, ?, ?)" {
		t.Errorf("count %s", count.SQL)
	}
	for _, c := range [][2]string{{"id", "1"}, {"nope", "x"}, {"name", ""}} {
		if _, _, _, err := Replace(testTable, c[0], c[1], "y"); !errors.Is(err, ErrBadRequest) {
			t.Errorf("Replace(%q, %q) error = %v", c[0], c[1], err)
		}
	}
}
