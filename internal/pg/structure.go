// SPDX-License-Identifier: GPL-3.0-or-later

package pg

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/stefanpejcic/gavran/internal/schema"
)

// ErrNotFound means the table does not exist or the user may not see it.
var ErrNotFound = errors.New("pg: table not found")

// Structure is one table's parts in the shapes the MySQL side uses, so the API and the grid treat both alike.
type Structure struct {
	Columns     []schema.Column
	Indexes     []schema.Index
	ForeignKeys []schema.ForeignKey
	Triggers    []schema.Trigger
	Key         []string
	View        bool
	// Kind is the relkind: r or p a table, v a view, m a materialized view, f a foreign table
	Kind    string
	Comment string
	// Constraints names the indexes behind primary key, unique and exclusion constraints
	Constraints map[string]bool
}

// ReadStructure reads a table, view or materialized view of a schema.
func ReadStructure(ctx context.Context, db *sql.DB, nsp, table string) (Structure, error) {
	s, err := ReadRowShape(ctx, db, nsp, table)
	if err != nil {
		return s, err
	}
	if s.Constraints, err = constraintIndexes(ctx, db, nsp, table); err != nil {
		return s, err
	}
	if s.ForeignKeys, err = foreignKeys(ctx, db, nsp, table); err != nil {
		return s, err
	}
	if s.Triggers, err = triggers(ctx, db, nsp, table); err != nil {
		return s, err
	}
	return s, nil
}

// ReadRowShape reads only what browsing rows needs: the kind and comment, the columns and the indexes that give the row key.
func ReadRowShape(ctx context.Context, db *sql.DB, nsp, table string) (Structure, error) {
	var s Structure
	var kind string
	err := db.QueryRowContext(ctx, `SELECT c.relkind, COALESCE(obj_description(c.oid, 'pg_class'), '') FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('r', 'p', 'v', 'm', 'f')`, nsp, table).Scan(&kind, &s.Comment)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	s.View = kind == "v" || kind == "m"
	s.Kind = kind
	if s.Columns, err = columns(ctx, db, nsp, table); err != nil {
		return s, err
	}
	if s.Indexes, err = indexes(ctx, db, nsp, table); err != nil {
		return s, err
	}
	s.Key = RowKey(s.Columns, s.Indexes)
	for _, ix := range s.Indexes {
		if ix.Primary {
			for i := range s.Columns {
				if slices.Contains(ix.Columns, s.Columns[i].Name) {
					s.Columns[i].Key = "PRI"
				}
			}
		}
	}
	return s, nil
}

// Kind classifies a PostgreSQL type for the grid from its name, its type kind (typtype) and its category.
func Kind(typname, typtype, category string) string {
	switch {
	case typname == "bytea":
		return "binary"
	case typname == "json" || typname == "jsonb":
		return "json"
	case typtype == "e":
		return "enum"
	case category == "N":
		return "number"
	case category == "D":
		return "date"
	}
	return "text"
}

// Columns reads a table's columns alone, for work that needs no keys.
func Columns(ctx context.Context, db *sql.DB, nsp, table string) ([]schema.Column, error) {
	return columns(ctx, db, nsp, table)
}

func columns(ctx context.Context, db *sql.DB, nsp, table string) ([]schema.Column, error) {
	rows, err := db.QueryContext(ctx, `SELECT a.attname, format_type(a.atttypid, a.atttypmod), t.typname, t.typtype, t.typcategory,
			NOT a.attnotnull, pg_get_expr(d.adbin, d.adrelid), a.attidentity, a.attgenerated,
			COALESCE(co.collname, ''), COALESCE(col_description(a.attrelid, a.attnum), '')
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace JOIN pg_type t ON t.oid = a.atttypid
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		LEFT JOIN pg_collation co ON co.oid = a.attcollation AND a.attcollation <> t.typcollation
		WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, nsp, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.Column{}
	for rows.Next() {
		var c schema.Column
		var typname, typtype, category, identity, generated string
		var def sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &typname, &typtype, &category, &c.Nullable, &def, &identity, &generated, &c.Collation, &c.Comment); err != nil {
			return nil, err
		}
		c.DataType = typname
		c.Kind = Kind(typname, typtype, category)
		switch {
		case generated == "s":
			c.Generated, c.Expression, c.Extra = true, def.String, "STORED GENERATED"
		case identity != "":
			c.AutoIncr, c.Extra = true, "identity"
		case def.Valid:
			d := def.String
			c.Default = &d
			// serial columns take their values from a sequence
			c.AutoIncr = strings.HasPrefix(d, "nextval(")
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func indexes(ctx context.Context, db *sql.DB, nsp, table string) ([]schema.Index, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.relname, ix.indisunique, ix.indisprimary, am.amname, COALESCE(a.attname, '')
		FROM pg_index ix
		JOIN pg_class c ON c.oid = ix.indrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class i ON i.oid = ix.indexrelid JOIN pg_am am ON am.oid = i.relam
		CROSS JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY k(attnum, ord)
		LEFT JOIN pg_attribute a ON a.attrelid = ix.indrelid AND a.attnum = k.attnum
		WHERE n.nspname = $1 AND c.relname = $2 AND k.ord <= ix.indnkeyatts
		ORDER BY ix.indisprimary DESC, i.relname, k.ord`, nsp, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.Index{}
	for rows.Next() {
		var name, am, col string
		var unique, primary bool
		if err := rows.Scan(&name, &unique, &primary, &am, &col); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].Name != name {
			out = append(out, schema.Index{Name: name, Unique: unique, Primary: primary, Type: strings.ToUpper(am)})
		}
		// an expression in the index has no column; it is shown as such
		if col == "" {
			col = "(expression)"
		}
		out[len(out)-1].Columns = append(out[len(out)-1].Columns, col)
	}
	return out, rows.Err()
}

func foreignKeys(ctx context.Context, db *sql.DB, nsp, table string) ([]schema.ForeignKey, error) {
	rows, err := db.QueryContext(ctx, `SELECT con.conname, a.attname, rn.nspname, rc.relname, ra.attname
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class rc ON rc.oid = con.confrelid JOIN pg_namespace rn ON rn.oid = rc.relnamespace
		CROSS JOIN LATERAL unnest(con.conkey, con.confkey) WITH ORDINALITY k(attnum, refnum, ord)
		JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.attnum
		JOIN pg_attribute ra ON ra.attrelid = con.confrelid AND ra.attnum = k.refnum
		WHERE con.contype = 'f' AND n.nspname = $1 AND c.relname = $2
		ORDER BY con.conname, k.ord`, nsp, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.ForeignKey{}
	for rows.Next() {
		var name, col, refSchema, refTable, refCol string
		if err := rows.Scan(&name, &col, &refSchema, &refTable, &refCol); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].Name != name {
			out = append(out, schema.ForeignKey{Name: name, RefSchema: refSchema, RefTable: refTable})
		}
		fk := &out[len(out)-1]
		fk.Columns = append(fk.Columns, col)
		fk.RefColumns = append(fk.RefColumns, refCol)
	}
	return out, rows.Err()
}

// triggers reads tgtype's bits: 2 before, 64 instead of, otherwise after; 4 insert, 8 delete, 16 update, 32 truncate
func triggers(ctx context.Context, db *sql.DB, nsp, table string) ([]schema.Trigger, error) {
	rows, err := db.QueryContext(ctx, `SELECT tg.tgname, tg.tgtype, pg_get_triggerdef(tg.oid)
		FROM pg_trigger tg JOIN pg_class c ON c.oid = tg.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE NOT tg.tgisinternal AND n.nspname = $1 AND c.relname = $2 ORDER BY tg.tgname`, nsp, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.Trigger{}
	for rows.Next() {
		var t schema.Trigger
		var tgtype int
		if err := rows.Scan(&t.Name, &tgtype, &t.Statement); err != nil {
			return nil, err
		}
		t.Timing = "AFTER"
		if tgtype&2 != 0 {
			t.Timing = "BEFORE"
		} else if tgtype&64 != 0 {
			t.Timing = "INSTEAD OF"
		}
		var events []string
		for bit, name := range map[int]string{4: "INSERT", 8: "DELETE", 16: "UPDATE", 32: "TRUNCATE"} {
			if tgtype&bit != 0 {
				events = append(events, name)
			}
		}
		slices.Sort(events)
		t.Event = strings.Join(events, " OR ")
		out = append(out, t)
	}
	return out, rows.Err()
}

// RowKey picks the columns that identify a row: the primary key, else a unique index on columns that are never NULL.
// Unlike MySQL there are no prefix keys, so text columns are fine.
func RowKey(cols []schema.Column, idx []schema.Index) []string {
	nullable := map[string]bool{}
	for _, c := range cols {
		nullable[c.Name] = c.Nullable
	}
	usable := func(ix schema.Index) bool {
		if !ix.Unique || len(ix.Columns) == 0 {
			return false
		}
		for _, name := range ix.Columns {
			if n, ok := nullable[name]; !ok || n {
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

// ColumnNames feeds the SQL editor's autocomplete: tables of public by their name, the rest as schema.table.
func ColumnNames(ctx context.Context, db *sql.DB) (map[string][]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT n.nspname, c.relname, a.attname
		FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f') AND a.attnum > 0 AND NOT a.attisdropped
			AND n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg\_toast%'
			AND has_schema_privilege(n.oid, 'USAGE')
		ORDER BY n.nspname, c.relname, a.attnum`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var nsp, table, col string
		if err := rows.Scan(&nsp, &table, &col); err != nil {
			return nil, err
		}
		if nsp != "public" {
			table = nsp + "." + table
		}
		out[table] = append(out[table], col)
	}
	return out, rows.Err()
}

func constraintIndexes(ctx context.Context, db *sql.DB, nsp, table string) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.relname FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class i ON i.oid = con.conindid
		WHERE n.nspname = $1 AND c.relname = $2 AND con.contype IN ('p', 'u', 'x')`, nsp, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

// View reads a view's SELECT and options in the shape MySQL views are read in.
func View(ctx context.Context, db *sql.DB, nsp, name string) (schema.ViewInfo, error) {
	var v schema.ViewInfo
	var opts []byte
	err := db.QueryRowContext(ctx, `SELECT pg_get_viewdef(c.oid, true), COALESCE(array_to_string(c.reloptions, ','), '')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('v', 'm')`, nsp, name).Scan(&v.Definition, &opts)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	v.Definition = strings.TrimRight(strings.TrimSpace(v.Definition), ";")
	v.Security = "DEFINER"
	for _, o := range strings.Split(string(opts), ",") {
		k, val, _ := strings.Cut(o, "=")
		switch {
		case k == "check_option":
			v.CheckOption = strings.ToUpper(val)
		case k == "security_invoker" && (val == "true" || val == "on" || val == "1"):
			v.Security = "INVOKER"
		}
	}
	return v, nil
}
