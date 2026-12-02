// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"strconv"
	"strings"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Default is a column default: "null", a literal "value", or an "expression" such as CURRENT_TIMESTAMP.
type Default struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Generated describes a generated column. The expression is SQL, which the user may run anyway.
type Generated struct {
	Expression string `json:"expression"`
	Stored     bool   `json:"stored"`
}

// Column defines one column.
type Column struct {
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Nullable      bool       `json:"nullable"`
	Default       *Default   `json:"default"`
	AutoIncrement bool       `json:"autoIncrement"`
	OnUpdateNow   bool       `json:"onUpdateNow"`
	Collation     string     `json:"collation"`
	Comment       string     `json:"comment"`
	Generated     *Generated `json:"generated"`
}

// Position places a column: First, or After a named column; neither keeps it where it is (or last).
type Position struct {
	First bool   `json:"first"`
	After string `json:"after"`
}

// IndexPart is a column in an index, with an optional prefix length.
type IndexPart struct {
	Column string `json:"column"`
	Length int    `json:"length"`
}

// Index defines a key; Kind is primary, unique, index, fulltext or spatial.
type Index struct {
	Name    string      `json:"name"`
	Kind    string      `json:"kind"`
	Columns []IndexPart `json:"columns"`
}

// ForeignKey defines a foreign key constraint.
type ForeignKey struct {
	Name        string   `json:"name"`
	Columns     []string `json:"columns"`
	RefDatabase string   `json:"refDatabase"`
	RefTable    string   `json:"refTable"`
	RefColumns  []string `json:"refColumns"`
	OnDelete    string   `json:"onDelete"`
	OnUpdate    string   `json:"onUpdate"`
}

// Options are table options; empty values are left alone.
type Options struct {
	Engine    string  `json:"engine"`
	Collation string  `json:"collation"`
	Comment   *string `json:"comment"`
	// Convert also converts existing text columns to the collation's charset
	Convert bool `json:"convert"`
}

var refActions = map[string]bool{"RESTRICT": true, "CASCADE": true, "SET NULL": true, "NO ACTION": true, "SET DEFAULT": true}

func q(name string) string { return dialect.QuoteIdent(name) }

func table(db, name string) string { return q(db) + "." + q(name) }

func checkName(kind, name string) error {
	if name == "" || len([]rune(name)) > 64 || strings.HasSuffix(name, " ") {
		return bad("invalid %s name %q", kind, name)
	}
	return nil
}

// ColumnSQL renders a column definition.
func ColumnSQL(c Column) (string, error) {
	if err := checkName("column", c.Name); err != nil {
		return "", err
	}
	typ, err := NormalizeType(c.Type)
	if err != nil {
		return "", err
	}
	parts := []string{q(c.Name), typ}
	if c.Collation != "" {
		if err := checkWord("collation", c.Collation); err != nil {
			return "", err
		}
		parts = append(parts, "COLLATE "+c.Collation)
	}
	if c.Generated != nil {
		expr := strings.TrimSpace(c.Generated.Expression)
		if expr == "" {
			return "", bad("generated column %q needs an expression", c.Name)
		}
		kind := "VIRTUAL"
		if c.Generated.Stored {
			kind = "STORED"
		}
		parts = append(parts, "GENERATED ALWAYS AS ("+expr+") "+kind)
		if !c.Nullable {
			parts = append(parts, "NOT NULL")
		}
	} else {
		if c.Nullable {
			parts = append(parts, "NULL")
		} else {
			parts = append(parts, "NOT NULL")
		}
		if c.Default != nil {
			switch c.Default.Kind {
			case "null":
				parts = append(parts, "DEFAULT NULL")
			case "value":
				parts = append(parts, "DEFAULT "+dialect.QuoteString(c.Default.Value))
			case "expression":
				expr := strings.TrimSpace(c.Default.Value)
				if expr == "" {
					return "", bad("empty default expression")
				}
				// CURRENT_TIMESTAMP and friends stand alone; other expressions need parentheses, and extra ones do no harm
				if !nowRe.MatchString(expr) {
					expr = "(" + expr + ")"
				}
				parts = append(parts, "DEFAULT "+expr)
			default:
				return "", bad("unknown default kind %q", c.Default.Kind)
			}
		}
		if c.OnUpdateNow {
			parts = append(parts, "ON UPDATE CURRENT_TIMESTAMP")
		}
		if c.AutoIncrement {
			parts = append(parts, "AUTO_INCREMENT")
		}
	}
	if c.Comment != "" {
		parts = append(parts, "COMMENT "+dialect.QuoteString(c.Comment))
	}
	return strings.Join(parts, " "), nil
}

func positionSQL(p Position) (string, error) {
	if p.First {
		return " FIRST", nil
	}
	if p.After != "" {
		if err := checkName("column", p.After); err != nil {
			return "", err
		}
		return " AFTER " + q(p.After), nil
	}
	return "", nil
}

// IndexSQL renders an index clause for CREATE TABLE or ALTER TABLE ADD.
func IndexSQL(ix Index) (string, error) {
	if len(ix.Columns) == 0 {
		return "", bad("an index needs columns")
	}
	cols := make([]string, len(ix.Columns))
	for i, p := range ix.Columns {
		if err := checkName("column", p.Column); err != nil {
			return "", err
		}
		cols[i] = q(p.Column)
		if p.Length < 0 || p.Length > 65535 {
			return "", bad("invalid prefix length")
		}
		if p.Length > 0 {
			cols[i] += "(" + strconv.Itoa(p.Length) + ")"
		}
	}
	list := " (" + strings.Join(cols, ", ") + ")"
	name := ""
	if ix.Name != "" {
		if err := checkName("index", ix.Name); err != nil {
			return "", err
		}
		name = " " + q(ix.Name)
	}
	switch ix.Kind {
	case "primary":
		return "PRIMARY KEY" + list, nil
	case "unique":
		return "UNIQUE KEY" + name + list, nil
	case "index", "":
		return "KEY" + name + list, nil
	case "fulltext":
		return "FULLTEXT KEY" + name + list, nil
	case "spatial":
		return "SPATIAL KEY" + name + list, nil
	}
	return "", bad("unknown index kind %q", ix.Kind)
}

// ForeignKeySQL renders a foreign key clause; db is the table's own database, used when RefDatabase is empty.
func ForeignKeySQL(db string, fk ForeignKey) (string, error) {
	if len(fk.Columns) == 0 || len(fk.Columns) != len(fk.RefColumns) {
		return "", bad("a foreign key needs the same number of columns on both sides")
	}
	if err := checkName("table", fk.RefTable); err != nil {
		return "", err
	}
	quoteAll := func(names []string) (string, error) {
		out := make([]string, len(names))
		for i, n := range names {
			if err := checkName("column", n); err != nil {
				return "", err
			}
			out[i] = q(n)
		}
		return strings.Join(out, ", "), nil
	}
	cols, err := quoteAll(fk.Columns)
	if err != nil {
		return "", err
	}
	refs, err := quoteAll(fk.RefColumns)
	if err != nil {
		return "", err
	}
	refDB := fk.RefDatabase
	if refDB == "" {
		refDB = db
	}
	s := ""
	if fk.Name != "" {
		if err := checkName("constraint", fk.Name); err != nil {
			return "", err
		}
		s = "CONSTRAINT " + q(fk.Name) + " "
	}
	s += "FOREIGN KEY (" + cols + ") REFERENCES " + table(refDB, fk.RefTable) + " (" + refs + ")"
	for _, a := range []struct{ on, action string }{{"DELETE", fk.OnDelete}, {"UPDATE", fk.OnUpdate}} {
		if a.action == "" {
			continue
		}
		act := strings.ToUpper(a.action)
		if !refActions[act] {
			return "", bad("unknown referential action %q", a.action)
		}
		s += " ON " + a.on + " " + act
	}
	return s, nil
}

func charsetOf(collation string) string {
	if collation == "binary" {
		return "binary"
	}
	cs, _, _ := strings.Cut(collation, "_")
	return cs
}

func optionsSQL(o Options, forAlter bool) ([]string, error) {
	var out []string
	if o.Engine != "" {
		if err := checkWord("engine", o.Engine); err != nil {
			return nil, err
		}
		out = append(out, "ENGINE="+o.Engine)
	}
	if o.Collation != "" {
		if err := checkWord("collation", o.Collation); err != nil {
			return nil, err
		}
		if forAlter && o.Convert {
			out = append(out, "CONVERT TO CHARACTER SET "+charsetOf(o.Collation)+" COLLATE "+o.Collation)
		} else {
			out = append(out, "DEFAULT CHARSET="+charsetOf(o.Collation)+" COLLATE="+o.Collation)
		}
	}
	if o.Comment != nil {
		out = append(out, "COMMENT="+dialect.QuoteString(*o.Comment))
	}
	return out, nil
}

// CreateTable renders CREATE TABLE.
func CreateTable(db, name string, cols []Column, indexes []Index, fks []ForeignKey, o Options) (string, error) {
	if err := checkName("table", name); err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "", bad("a table needs at least one column")
	}
	var defs []string
	for _, c := range cols {
		s, err := ColumnSQL(c)
		if err != nil {
			return "", err
		}
		defs = append(defs, s)
	}
	for _, ix := range indexes {
		s, err := IndexSQL(ix)
		if err != nil {
			return "", err
		}
		defs = append(defs, s)
	}
	for _, fk := range fks {
		s, err := ForeignKeySQL(db, fk)
		if err != nil {
			return "", err
		}
		defs = append(defs, s)
	}
	opts, err := optionsSQL(o, false)
	if err != nil {
		return "", err
	}
	s := "CREATE TABLE " + table(db, name) + " (\n  " + strings.Join(defs, ",\n  ") + "\n)"
	if len(opts) > 0 {
		s += " " + strings.Join(opts, " ")
	}
	return s, nil
}

// Op is one change in an ALTER TABLE. Op names: add_column, change_column, drop_column,
// add_index, drop_index, add_foreign_key, drop_foreign_key, options.
type Op struct {
	Op         string      `json:"op"`
	Name       string      `json:"name"`
	Column     *Column     `json:"column"`
	Position   Position    `json:"position"`
	Index      *Index      `json:"index"`
	ForeignKey *ForeignKey `json:"foreignKey"`
	Options    *Options    `json:"options"`
}

// AlterTable renders one ALTER TABLE with every op as a clause, so the changes apply together.
func AlterTable(db, name string, ops []Op) (string, error) {
	if err := checkName("table", name); err != nil {
		return "", err
	}
	if len(ops) == 0 {
		return "", bad("nothing to change")
	}
	var clauses []string
	for _, op := range ops {
		var c string
		switch op.Op {
		case "add_column", "change_column":
			if op.Column == nil {
				return "", bad("%s needs a column", op.Op)
			}
			def, err := ColumnSQL(*op.Column)
			if err != nil {
				return "", err
			}
			pos, err := positionSQL(op.Position)
			if err != nil {
				return "", err
			}
			if op.Op == "add_column" {
				c = "ADD COLUMN " + def + pos
			} else {
				if err := checkName("column", op.Name); err != nil {
					return "", err
				}
				c = "CHANGE COLUMN " + q(op.Name) + " " + def + pos
			}
		case "drop_column":
			if err := checkName("column", op.Name); err != nil {
				return "", err
			}
			c = "DROP COLUMN " + q(op.Name)
		case "add_index":
			if op.Index == nil {
				return "", bad("add_index needs an index")
			}
			s, err := IndexSQL(*op.Index)
			if err != nil {
				return "", err
			}
			c = "ADD " + s
		case "drop_index":
			if op.Name == "PRIMARY" {
				c = "DROP PRIMARY KEY"
				break
			}
			if err := checkName("index", op.Name); err != nil {
				return "", err
			}
			c = "DROP INDEX " + q(op.Name)
		case "add_foreign_key":
			if op.ForeignKey == nil {
				return "", bad("add_foreign_key needs a foreign key")
			}
			s, err := ForeignKeySQL(db, *op.ForeignKey)
			if err != nil {
				return "", err
			}
			c = "ADD " + s
		case "drop_foreign_key":
			if err := checkName("constraint", op.Name); err != nil {
				return "", err
			}
			c = "DROP FOREIGN KEY " + q(op.Name)
		case "options":
			if op.Options == nil {
				return "", bad("options needs options")
			}
			opts, err := optionsSQL(*op.Options, true)
			if err != nil {
				return "", err
			}
			if len(opts) == 0 {
				return "", bad("nothing to change")
			}
			c = strings.Join(opts, ", ")
		default:
			return "", bad("unknown op %q", op.Op)
		}
		clauses = append(clauses, c)
	}
	return "ALTER TABLE " + table(db, name) + "\n  " + strings.Join(clauses, ",\n  "), nil
}

// RenameTable renders RENAME TABLE, which can also move a table to another database.
func RenameTable(db, name, toDB, to string) (string, error) {
	if err := checkName("table", name); err != nil {
		return "", err
	}
	if err := checkName("table", to); err != nil {
		return "", err
	}
	if toDB == "" {
		toDB = db
	}
	return "RENAME TABLE " + table(db, name) + " TO " + table(toDB, to), nil
}

// CopyTable renders the statements that copy a table's structure and, if asked, its rows.
// columns lists the non-generated columns, which are the only ones rows can be copied into.
func CopyTable(db, name, toDB, to string, data bool, columns []string) ([]string, error) {
	if err := checkName("table", name); err != nil {
		return nil, err
	}
	if err := checkName("table", to); err != nil {
		return nil, err
	}
	if toDB == "" {
		toDB = db
	}
	out := []string{"CREATE TABLE " + table(toDB, to) + " LIKE " + table(db, name)}
	if data {
		if len(columns) == 0 {
			return nil, bad("no columns to copy")
		}
		list := make([]string, len(columns))
		for i, c := range columns {
			list[i] = q(c)
		}
		cols := strings.Join(list, ", ")
		out = append(out, "INSERT INTO "+table(toDB, to)+" ("+cols+") SELECT "+cols+" FROM "+table(db, name))
	}
	return out, nil
}

// TruncateTable renders TRUNCATE TABLE.
func TruncateTable(db, name string) (string, error) {
	if err := checkName("table", name); err != nil {
		return "", err
	}
	return "TRUNCATE TABLE " + table(db, name), nil
}

// DropTable renders DROP TABLE or DROP VIEW.
func DropTable(db, name string, view bool) (string, error) {
	if err := checkName("table", name); err != nil {
		return "", err
	}
	if view {
		return "DROP VIEW " + table(db, name), nil
	}
	return "DROP TABLE " + table(db, name), nil
}
