// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stefanpejcic/gavran/internal/schema"
)

func str(s string) *string { return &s }

func TestColumnSQL(t *testing.T) {
	cases := []struct {
		c    Column
		want string
	}{
		{Column{Name: "id", Type: "INT UNSIGNED", AutoIncrement: true}, "`id` int unsigned NOT NULL AUTO_INCREMENT"},
		{Column{Name: "na`me", Type: "varchar(100)", Nullable: true, Default: &Default{Kind: "null"}, Collation: "utf8mb4_bin", Comment: "it's"},
			"`na``me` varchar(100) COLLATE utf8mb4_bin NULL DEFAULT NULL COMMENT 'it\\'s'"},
		{Column{Name: "s", Type: "enum('a','b')", Default: &Default{Kind: "value", Value: "a"}}, "`s` enum('a','b') NOT NULL DEFAULT 'a'"},
		{Column{Name: "at", Type: "timestamp", Default: &Default{Kind: "expression", Value: "CURRENT_TIMESTAMP"}, OnUpdateNow: true},
			"`at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
		{Column{Name: "u", Type: "char(36)", Default: &Default{Kind: "expression", Value: "uuid()"}}, "`u` char(36) NOT NULL DEFAULT (uuid())"},
		{Column{Name: "t", Type: "decimal(12,2)", Nullable: true, Generated: &Generated{Expression: "price * qty", Stored: true}},
			"`t` decimal(12,2) GENERATED ALWAYS AS (price * qty) STORED"},
	}
	for _, tc := range cases {
		got, err := ColumnSQL(tc.c)
		if err != nil || got != tc.want {
			t.Errorf("got  %s %v\nwant %s", got, err, tc.want)
		}
	}
	for name, c := range map[string]Column{
		"bad type":       {Name: "a", Type: "int; DROP TABLE x"},
		"bad collation":  {Name: "a", Type: "int", Collation: "x y"},
		"empty name":     {Type: "int"},
		"bad default":    {Name: "a", Type: "int", Default: &Default{Kind: "raw"}},
		"empty generate": {Name: "a", Type: "int", Generated: &Generated{}},
	} {
		if _, err := ColumnSQL(c); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestCreateTable(t *testing.T) {
	got, err := CreateTable("shop", "new`t", []Column{
		{Name: "id", Type: "int", AutoIncrement: true},
		{Name: "customer_id", Type: "int unsigned"},
		{Name: "title", Type: "varchar(200)"},
	}, []Index{
		{Kind: "primary", Columns: []IndexPart{{Column: "id"}}},
		{Name: "idx_title", Columns: []IndexPart{{Column: "title", Length: 20}}},
	}, []ForeignKey{
		{Name: "fk_c", Columns: []string{"customer_id"}, RefTable: "customers", RefColumns: []string{"id"}, OnDelete: "cascade"},
	}, Options{Engine: "InnoDB", Collation: "utf8mb4_unicode_ci", Comment: str("x")})
	want := "CREATE TABLE `shop`.`new``t` (\n" +
		"  `id` int NOT NULL AUTO_INCREMENT,\n" +
		"  `customer_id` int unsigned NOT NULL,\n" +
		"  `title` varchar(200) NOT NULL,\n" +
		"  PRIMARY KEY (`id`),\n" +
		"  KEY `idx_title` (`title`(20)),\n" +
		"  CONSTRAINT `fk_c` FOREIGN KEY (`customer_id`) REFERENCES `shop`.`customers` (`id`) ON DELETE CASCADE\n" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='x'"
	if err != nil || got != want {
		t.Errorf("got\n%s %v\nwant\n%s", got, err, want)
	}
	if _, err := CreateTable("d", "t", nil, nil, nil, Options{}); !errors.Is(err, ErrInvalid) {
		t.Error("table without columns accepted")
	}
	if _, err := CreateTable("d", "t", []Column{{Name: "a", Type: "int"}}, nil, nil, Options{Engine: "InnoDB; DROP"}); !errors.Is(err, ErrInvalid) {
		t.Error("bad engine accepted")
	}
}

func TestAlterTable(t *testing.T) {
	got, err := AlterTable("shop", "orders", []Op{
		{Op: "add_column", Column: &Column{Name: "ref", Type: "varchar(20)", Nullable: true}, Position: Position{After: "id"}},
		{Op: "change_column", Name: "note", Column: &Column{Name: "notes", Type: "text", Nullable: true}, Position: Position{First: true}},
		{Op: "drop_column", Name: "old"},
		{Op: "add_index", Index: &Index{Name: "uq_ref", Kind: "unique", Columns: []IndexPart{{Column: "ref"}}}},
		{Op: "drop_index", Name: "PRIMARY"},
		{Op: "drop_index", Name: "idx_x"},
		{Op: "add_foreign_key", ForeignKey: &ForeignKey{Columns: []string{"a"}, RefDatabase: "other", RefTable: "t", RefColumns: []string{"b"}, OnUpdate: "SET NULL"}},
		{Op: "drop_foreign_key", Name: "fk_old"},
		{Op: "options", Options: &Options{Engine: "MyISAM", Collation: "utf8mb4_bin", Convert: true}},
	})
	want := "ALTER TABLE `shop`.`orders`\n" +
		"  ADD COLUMN `ref` varchar(20) NULL AFTER `id`,\n" +
		"  CHANGE COLUMN `note` `notes` text NULL FIRST,\n" +
		"  DROP COLUMN `old`,\n" +
		"  ADD UNIQUE KEY `uq_ref` (`ref`),\n" +
		"  DROP PRIMARY KEY,\n" +
		"  DROP INDEX `idx_x`,\n" +
		"  ADD FOREIGN KEY (`a`) REFERENCES `other`.`t` (`b`) ON UPDATE SET NULL,\n" +
		"  DROP FOREIGN KEY `fk_old`,\n" +
		"  ENGINE=MyISAM, CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
	if err != nil || got != want {
		t.Errorf("got\n%s %v\nwant\n%s", got, err, want)
	}
	for name, op := range map[string]Op{
		"unknown op":    {Op: "raw"},
		"bad action":    {Op: "add_foreign_key", ForeignKey: &ForeignKey{Columns: []string{"a"}, RefTable: "t", RefColumns: []string{"b"}, OnDelete: "DROP"}},
		"column count":  {Op: "add_foreign_key", ForeignKey: &ForeignKey{Columns: []string{"a"}, RefTable: "t", RefColumns: []string{"b", "c"}}},
		"empty index":   {Op: "add_index", Index: &Index{Kind: "index"}},
		"index kind":    {Op: "add_index", Index: &Index{Kind: "hash", Columns: []IndexPart{{Column: "a"}}}},
		"empty options": {Op: "options", Options: &Options{}},
	} {
		if _, err := AlterTable("d", "t", []Op{op}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestTableStatements(t *testing.T) {
	r, _ := RenameTable("a", "t", "", "u")
	tr, _ := TruncateTable("a", "t")
	d, _ := DropTable("a", "t", false)
	v, _ := DropTable("a", "v", true)
	if r != "RENAME TABLE `a`.`t` TO `a`.`u`" || tr != "TRUNCATE TABLE `a`.`t`" || d != "DROP TABLE `a`.`t`" || v != "DROP VIEW `a`.`v`" {
		t.Errorf("%s | %s | %s | %s", r, tr, d, v)
	}
	c, _ := CopyTable("a", "t", "b", "t2", true, []string{"id", "x"})
	if !reflect.DeepEqual(c, []string{"CREATE TABLE `b`.`t2` LIKE `a`.`t`", "INSERT INTO `b`.`t2` (`id`, `x`) SELECT `id`, `x` FROM `a`.`t`"}) {
		t.Errorf("%q", c)
	}
}

func TestFromSchema(t *testing.T) {
	cases := []struct {
		c       schema.Column
		mariadb bool
		want    *Default
	}{
		{schema.Column{Type: "varchar(10)", Default: str("abc")}, false, &Default{Kind: "value", Value: "abc"}},
		{schema.Column{Type: "varchar(10)", Default: str("'it''s'")}, true, &Default{Kind: "value", Value: "it's"}},
		{schema.Column{Type: "int", Default: str("5")}, true, &Default{Kind: "value", Value: "5"}},
		{schema.Column{Type: "int", Nullable: true, Default: str("NULL")}, true, &Default{Kind: "null"}},
		{schema.Column{Type: "int", Nullable: true}, false, &Default{Kind: "null"}},
		{schema.Column{Type: "int"}, false, nil},
		{schema.Column{Type: "datetime", Default: str("CURRENT_TIMESTAMP"), Extra: "DEFAULT_GENERATED on update CURRENT_TIMESTAMP"}, false, &Default{Kind: "expression", Value: "CURRENT_TIMESTAMP"}},
		{schema.Column{Type: "datetime", Default: str("current_timestamp()"), Extra: "on update current_timestamp()"}, true, &Default{Kind: "expression", Value: "current_timestamp()"}},
	}
	for _, tc := range cases {
		got := FromSchema(tc.c, tc.mariadb)
		if !reflect.DeepEqual(got.Default, tc.want) {
			t.Errorf("%+v: %+v", tc.c, got.Default)
		}
	}
	g := FromSchema(schema.Column{Type: "int", Generated: true, Expression: "a + 1", Extra: "STORED GENERATED"}, false)
	if g.Generated == nil || !g.Generated.Stored || g.Default != nil {
		t.Errorf("generated %+v", g)
	}
	if !FromSchema(schema.Column{Type: "timestamp", Default: str("CURRENT_TIMESTAMP"), Extra: "DEFAULT_GENERATED on update CURRENT_TIMESTAMP"}, false).OnUpdateNow {
		t.Error("on update lost")
	}
}
