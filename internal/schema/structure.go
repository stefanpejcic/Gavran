// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Column is one column of a table, as information_schema describes it.
type Column struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	DataType  string  `json:"dataType"`
	Nullable  bool    `json:"nullable"`
	Default   *string `json:"default"`
	Key       string  `json:"key"`
	Extra     string  `json:"extra"`
	Generated bool    `json:"generated"`
	AutoIncr  bool    `json:"autoIncrement"`
	Collation string  `json:"collation"`
	Comment   string  `json:"comment"`
	// Expression is the generation expression of a generated column
	Expression string `json:"expression,omitempty"`
	// Kind tells the grid how values travel: number, text, binary, bit, spatial, json, date, enum, set
	Kind string `json:"kind"`
}

// Index is a key on a table; Columns are in key order.
type Index struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Primary bool     `json:"primary"`
	Type    string   `json:"type"`
	Columns []string `json:"columns"`
}

// ForeignKey links columns to another table.
type ForeignKey struct {
	Name       string   `json:"name"`
	Columns    []string `json:"columns"`
	RefSchema  string   `json:"refSchema"`
	RefTable   string   `json:"refTable"`
	RefColumns []string `json:"refColumns"`
}

// Kind classifies a MySQL data type for display and editing.
func Kind(dataType string) string {
	switch strings.ToLower(dataType) {
	case "tinyint", "smallint", "mediumint", "int", "integer", "bigint", "decimal", "numeric", "float", "double", "real":
		return "number"
	case "binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob":
		return "binary"
	case "bit":
		return "bit"
	case "geometry", "point", "linestring", "polygon", "multipoint", "multilinestring", "multipolygon", "geometrycollection", "geomcollection":
		return "spatial"
	case "json":
		return "json"
	case "date", "datetime", "timestamp", "time", "year":
		return "date"
	case "enum":
		return "enum"
	case "set":
		return "set"
	}
	return "text"
}

// Columns lists a table's columns in order.
func Columns(ctx context.Context, db *sql.DB, database, table string) ([]Column, error) {
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT,
			COLUMN_KEY, EXTRA, COALESCE(COLLATION_NAME, ''), COLUMN_COMMENT, COALESCE(GENERATION_EXPRESSION, '')
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Column{}
	for rows.Next() {
		var c Column
		var nullable string
		var def sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &c.DataType, &nullable, &def, &c.Key, &c.Extra, &c.Collation, &c.Comment, &c.Expression); err != nil {
			return nil, err
		}
		c.Nullable = nullable == "YES"
		if def.Valid {
			c.Default = &def.String
		}
		extra := strings.ToUpper(c.Extra)
		// MySQL marks expression defaults DEFAULT_GENERATED, which is not a generated column
		c.Generated = strings.Contains(extra, "VIRTUAL") || strings.Contains(extra, "PERSISTENT") || strings.Contains(extra, "STORED")
		c.AutoIncr = strings.Contains(extra, "AUTO_INCREMENT")
		c.Kind = Kind(c.DataType)
		out = append(out, c)
	}
	return out, rows.Err()
}

// Indexes lists a table's keys, primary first.
func Indexes(ctx context.Context, db *sql.DB, database, table string) ([]Index, error) {
	rows, err := db.QueryContext(ctx, `SELECT INDEX_NAME, NON_UNIQUE, INDEX_TYPE, COLUMN_NAME
		FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY INDEX_NAME = 'PRIMARY' DESC, INDEX_NAME, SEQ_IN_INDEX`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Index{}
	for rows.Next() {
		var name, typ string
		var nonUnique int
		var col sql.NullString
		if err := rows.Scan(&name, &nonUnique, &typ, &col); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			out = append(out, Index{Name: name, Unique: nonUnique == 0, Primary: name == "PRIMARY", Type: typ, Columns: []string{}})
		}
		// functional key parts have no column
		if col.Valid {
			out[len(out)-1].Columns = append(out[len(out)-1].Columns, col.String)
		}
	}
	return out, rows.Err()
}

// ForeignKeys lists a table's outgoing foreign keys.
func ForeignKeys(ctx context.Context, db *sql.DB, database, table string) ([]ForeignKey, error) {
	rows, err := db.QueryContext(ctx, `SELECT CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_SCHEMA, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
		FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY CONSTRAINT_NAME, ORDINAL_POSITION`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ForeignKey{}
	for rows.Next() {
		var name, col, rs, rt, rc string
		if err := rows.Scan(&name, &col, &rs, &rt, &rc); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			out = append(out, ForeignKey{Name: name, RefSchema: rs, RefTable: rt})
		}
		fk := &out[len(out)-1]
		fk.Columns = append(fk.Columns, col)
		fk.RefColumns = append(fk.RefColumns, rc)
	}
	return out, rows.Err()
}

// RowKey picks the columns that identify one row: the primary key, else a unique key over NOT NULL columns.
// Nil means the grid stays read-only, since an edit could hit several identical rows.
func RowKey(cols []Column, idx []Index) []string {
	byName := map[string]Column{}
	for _, c := range cols {
		byName[c.Name] = c
	}
	usable := func(ix Index) bool {
		if !ix.Unique || len(ix.Columns) == 0 {
			return false
		}
		for _, name := range ix.Columns {
			c, ok := byName[name]
			// prefix keys on long text and blob columns do not identify a full value we can send back
			if !ok || c.Nullable || c.Kind == "spatial" || strings.Contains(strings.ToLower(c.DataType), "text") || strings.Contains(strings.ToLower(c.DataType), "blob") {
				return false
			}
		}
		return true
	}
	for _, ix := range idx {
		if ix.Primary && usable(ix) {
			return ix.Columns
		}
	}
	for _, ix := range idx {
		if usable(ix) {
			return ix.Columns
		}
	}
	return nil
}

// Trigger is a trigger on a table.
type Trigger struct {
	Name      string `json:"name"`
	Timing    string `json:"timing"`
	Event     string `json:"event"`
	Statement string `json:"statement"`
	Table     string `json:"table,omitempty"`
	Definer   string `json:"definer,omitempty"`
}

// Triggers lists a table's triggers.
func Triggers(ctx context.Context, db *sql.DB, database, table string) ([]Trigger, error) {
	rows, err := db.QueryContext(ctx, `SELECT TRIGGER_NAME, ACTION_TIMING, EVENT_MANIPULATION, ACTION_STATEMENT
		FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA = ? AND EVENT_OBJECT_TABLE = ? ORDER BY ACTION_ORDER, TRIGGER_NAME`, database, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trigger{}
	for rows.Next() {
		var t Trigger
		if err := rows.Scan(&t.Name, &t.Timing, &t.Event, &t.Statement); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// IsView reports whether the named table is a view.
func IsView(ctx context.Context, db *sql.DB, database, table string) (bool, error) {
	var typ string
	err := db.QueryRowContext(ctx, "SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?", database, table).Scan(&typ)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return typ == "VIEW", err
}

// ColumnNames maps every table of a database to its column names, for editor autocomplete.
func ColumnNames(ctx context.Context, db *sql.DB, database string) (map[string][]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME, ORDINAL_POSITION`, database)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var t, c string
		if err := rows.Scan(&t, &c); err != nil {
			return nil, err
		}
		out[t] = append(out[t], c)
	}
	return out, rows.Err()
}

// TableOptions are a table's engine, default collation and comment.
type TableOptions struct {
	Engine    string `json:"engine"`
	Collation string `json:"collation"`
	Comment   string `json:"comment"`
}

// Options reads a table's options.
func Options(ctx context.Context, db *sql.DB, database, table string) (TableOptions, error) {
	var o TableOptions
	var engine, coll sql.NullString
	err := db.QueryRowContext(ctx, `SELECT ENGINE, TABLE_COLLATION, TABLE_COMMENT FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?`, database, table).Scan(&engine, &coll, &o.Comment)
	o.Engine, o.Collation = engine.String, coll.String
	return o, err
}

// Engines lists the storage engines the server supports, default first.
func Engines(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT ENGINE FROM information_schema.ENGINES WHERE SUPPORT IN ('YES', 'DEFAULT') ORDER BY SUPPORT = 'DEFAULT' DESC, ENGINE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
