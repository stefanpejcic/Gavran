// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"slices"
	"testing"

	"github.com/stefanpejcic/gavran/internal/schema"
)

func TestKind(t *testing.T) {
	for _, tc := range []struct{ typname, typtype, category, want string }{
		{"int4", "b", "N", "number"}, {"numeric", "b", "N", "number"}, {"bytea", "b", "U", "binary"},
		{"jsonb", "b", "U", "json"}, {"order_status", "e", "E", "enum"}, {"timestamptz", "b", "D", "date"},
		{"text", "b", "S", "text"}, {"_text", "b", "A", "text"}, {"uuid", "b", "U", "text"}, {"bool", "b", "B", "text"},
	} {
		if got := Kind(tc.typname, tc.typtype, tc.category); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.typname, got, tc.want)
		}
	}
}

func TestRowKey(t *testing.T) {
	cols := []schema.Column{{Name: "ime"}, {Name: "grad", Nullable: true}, {Name: "id"}}
	if k := RowKey(cols, []schema.Index{{Name: "pk", Primary: true, Unique: true, Columns: []string{"ime"}}}); !slices.Equal(k, []string{"ime"}) {
		t.Errorf("text primary key %v", k)
	}
	if k := RowKey(cols, []schema.Index{{Name: "u", Unique: true, Columns: []string{"grad"}}}); k != nil {
		t.Errorf("nullable unique %v", k)
	}
	if k := RowKey(cols, []schema.Index{{Name: "u", Unique: true, Columns: []string{"id"}}}); !slices.Equal(k, []string{"id"}) {
		t.Errorf("unique %v", k)
	}
}
