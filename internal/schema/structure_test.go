// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"strings"
	"testing"
)

func TestKind(t *testing.T) {
	for typ, want := range map[string]string{
		"bigint": "number", "DECIMAL": "number", "varchar": "text", "longtext": "text", "blob": "binary",
		"varbinary": "binary", "bit": "bit", "point": "spatial", "json": "json", "datetime": "date", "enum": "enum", "set": "set",
	} {
		if got := Kind(typ); got != want {
			t.Errorf("Kind(%s) = %s", typ, got)
		}
	}
}

func TestRowKey(t *testing.T) {
	cols := []Column{
		{Name: "id", DataType: "int", Kind: "number"},
		{Name: "code", DataType: "varchar", Kind: "text"},
		{Name: "maybe", DataType: "varchar", Nullable: true, Kind: "text"},
		{Name: "body", DataType: "text", Kind: "text"},
		{Name: "a", DataType: "int", Kind: "number"},
		{Name: "b", DataType: "varchar", Kind: "text"},
	}
	cases := []struct {
		name string
		idx  []Index
		want string
	}{
		{"primary", []Index{{Name: "uq", Unique: true, Columns: []string{"code"}}, {Name: "PRIMARY", Primary: true, Unique: true, Columns: []string{"id"}}}, "id"},
		{"composite primary", []Index{{Name: "PRIMARY", Primary: true, Unique: true, Columns: []string{"a", "b"}}}, "a,b"},
		{"unique not null", []Index{{Name: "ix", Columns: []string{"id"}}, {Name: "uq", Unique: true, Columns: []string{"code"}}}, "code"},
		{"unique nullable", []Index{{Name: "uq", Unique: true, Columns: []string{"maybe"}}}, ""},
		{"unique on text prefix", []Index{{Name: "uq", Unique: true, Columns: []string{"body"}}}, ""},
		{"none", nil, ""},
	}
	for _, tc := range cases {
		if got := strings.Join(RowKey(cols, tc.idx), ","); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}
