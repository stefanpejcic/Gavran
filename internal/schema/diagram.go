// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
)

// DiagramColumn is the part of a column the designer draws.
type DiagramColumn struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Key      string `json:"key"`
	Nullable bool   `json:"nullable"`
}

// DiagramTable is one box of the designer.
type DiagramTable struct {
	Name    string          `json:"name"`
	View    bool            `json:"view"`
	Columns []DiagramColumn `json:"columns"`
}

// DiagramForeignKey is one line of the designer, from Table to RefTable.
type DiagramForeignKey struct {
	Table string `json:"table"`
	ForeignKey
}

// Diagram is every table of a database with its columns and foreign keys.
type Diagram struct {
	Tables      []DiagramTable      `json:"tables"`
	ForeignKeys []DiagramForeignKey `json:"foreignKeys"`
}

// ReadDiagram reads a database's tables, columns and foreign keys in three queries, whatever its size.
func ReadDiagram(ctx context.Context, db *sql.DB, database string) (Diagram, error) {
	out := Diagram{Tables: []DiagramTable{}, ForeignKeys: []DiagramForeignKey{}}
	if err := diagramTables(ctx, db, database, &out); err != nil {
		return out, err
	}
	if err := diagramColumns(ctx, db, database, &out); err != nil {
		return out, err
	}
	return out, diagramKeys(ctx, db, database, &out)
}

func diagramTables(ctx context.Context, db *sql.DB, database string, out *Diagram) error {
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME, TABLE_TYPE FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME`, database)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		t := DiagramTable{Columns: []DiagramColumn{}}
		var typ string
		if err := rows.Scan(&t.Name, &typ); err != nil {
			return err
		}
		t.View = typ == "VIEW"
		out.Tables = append(out.Tables, t)
	}
	return rows.Err()
}

func diagramColumns(ctx context.Context, db *sql.DB, database string, out *Diagram) error {
	at := map[string]int{}
	for i, t := range out.Tables {
		at[t.Name] = i
	}
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, COLUMN_KEY, IS_NULLABLE
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME, ORDINAL_POSITION`, database)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, nullable string
		var c DiagramColumn
		if err := rows.Scan(&table, &c.Name, &c.Type, &c.Key, &nullable); err != nil {
			return err
		}
		c.Nullable = nullable == "YES"
		if i, ok := at[table]; ok {
			out.Tables[i].Columns = append(out.Tables[i].Columns, c)
		}
	}
	return rows.Err()
}

func diagramKeys(ctx context.Context, db *sql.DB, database string, out *Diagram) error {
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME, CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_SCHEMA, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
		FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = ? AND REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION`, database)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, name, col, rs, rt, rc string
		if err := rows.Scan(&table, &name, &col, &rs, &rt, &rc); err != nil {
			return err
		}
		n := len(out.ForeignKeys)
		if n == 0 || out.ForeignKeys[n-1].Table != table || out.ForeignKeys[n-1].Name != name {
			out.ForeignKeys = append(out.ForeignKeys, DiagramForeignKey{Table: table, ForeignKey: ForeignKey{Name: name, RefSchema: rs, RefTable: rt}})
		}
		fk := &out.ForeignKeys[len(out.ForeignKeys)-1]
		fk.Columns = append(fk.Columns, col)
		fk.RefColumns = append(fk.RefColumns, rc)
	}
	return rows.Err()
}
