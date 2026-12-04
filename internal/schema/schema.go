// SPDX-License-Identifier: GPL-3.0-or-later

// Package schema reads databases, tables and their structure through information_schema, as the logged-in user.
package schema

import (
	"context"
	"database/sql"
	"errors"
	"regexp"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// DetectServer asks the server what it is.
func DetectServer(ctx context.Context, db *sql.DB) (dialect.Server, error) {
	var version, comment string
	if err := db.QueryRowContext(ctx, "SELECT VERSION(), @@version_comment").Scan(&version, &comment); err != nil {
		return dialect.Server{}, err
	}
	return dialect.ParseServer(version, comment), nil
}

// withStats runs fn on one connection that sees fresh table statistics, which MySQL 8 caches for a day by default.
func withStats(ctx context.Context, db *sql.DB, srv dialect.Server, fn func(*sql.Conn) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if srv.HasStatsExpiry() {
		if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry = 0"); err != nil {
			return err
		}
	}
	return fn(conn)
}

// Database is one entry of the database list.
type Database struct {
	Name   string `json:"name"`
	Tables int    `json:"tables"`
	Size   int64  `json:"size"`
}

// Databases lists what the user can see, with table counts and sizes.
func Databases(ctx context.Context, db *sql.DB, srv dialect.Server) ([]Database, error) {
	out := []Database{}
	err := withStats(ctx, db, srv, func(conn *sql.Conn) error {
		names, err := queryStrings(ctx, conn, "SHOW DATABASES")
		if err != nil {
			return err
		}
		idx := map[string]int{}
		for _, n := range names {
			idx[n] = len(out)
			out = append(out, Database{Name: n})
		}
		rows, err := conn.QueryContext(ctx, `SELECT TABLE_SCHEMA, COUNT(*), COALESCE(SUM(DATA_LENGTH + INDEX_LENGTH), 0)
			FROM information_schema.TABLES GROUP BY TABLE_SCHEMA`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var count int
			var size int64
			if err := rows.Scan(&name, &count, &size); err != nil {
				return err
			}
			if i, ok := idx[name]; ok {
				out[i].Tables, out[i].Size = count, size
			}
		}
		return rows.Err()
	})
	return out, err
}

// Table is one entry of a database's table list; views have no engine, rows or size.
type Table struct {
	// Schema is the PostgreSQL schema the table sits in; MySQL has none
	Schema    string `json:"schema,omitempty"`
	Name      string `json:"name"`
	View      bool   `json:"view"`
	Engine    string `json:"engine"`
	Rows      *int64 `json:"rows"`
	DataSize  int64  `json:"dataSize"`
	IndexSize int64  `json:"indexSize"`
	Collation string `json:"collation"`
	Comment   string `json:"comment"`
}

// Tables lists tables and views of one database; InnoDB row counts are estimates.
func Tables(ctx context.Context, db *sql.DB, srv dialect.Server, database string) ([]Table, error) {
	out := []Table{}
	err := withStats(ctx, db, srv, func(conn *sql.Conn) error {
		rows, err := conn.QueryContext(ctx, `SELECT TABLE_NAME, TABLE_TYPE, COALESCE(ENGINE, ''), TABLE_ROWS,
				COALESCE(DATA_LENGTH, 0), COALESCE(INDEX_LENGTH, 0), COALESCE(TABLE_COLLATION, ''), COALESCE(TABLE_COMMENT, '')
			FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME`, database)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t Table
			var typ string
			var n sql.NullInt64
			if err := rows.Scan(&t.Name, &typ, &t.Engine, &n, &t.DataSize, &t.IndexSize, &t.Collation, &t.Comment); err != nil {
				return err
			}
			t.View = typ == "VIEW"
			if n.Valid && !t.View {
				t.Rows = &n.Int64
			}
			if t.View {
				t.Comment = ""
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

// Collation is a collation the server offers.
type Collation struct {
	Name    string `json:"name"`
	Charset string `json:"charset"`
	Default bool   `json:"default"`
}

// Collations lists collations for the create forms.
func Collations(ctx context.Context, db *sql.DB) ([]Collation, error) {
	rows, err := db.QueryContext(ctx, `SELECT COLLATION_NAME, CHARACTER_SET_NAME, COALESCE(IS_DEFAULT, '')
		FROM information_schema.COLLATIONS WHERE CHARACTER_SET_NAME IS NOT NULL ORDER BY CHARACTER_SET_NAME, COLLATION_NAME`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collation{}
	for rows.Next() {
		var c Collation
		var def string
		if err := rows.Scan(&c.Name, &c.Charset, &def); err != nil {
			return nil, err
		}
		c.Default = def == "Yes"
		out = append(out, c)
	}
	return out, rows.Err()
}

// ServerCollation returns the server's default collation, preselected in forms.
func ServerCollation(ctx context.Context, db *sql.DB) (string, error) {
	var c string
	err := db.QueryRowContext(ctx, "SELECT @@collation_server").Scan(&c)
	return c, err
}

var collationRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// ErrInvalidName is returned for names Gavran will not put into DDL.
var ErrInvalidName = errors.New("schema: invalid name")

// CreateDatabaseSQL builds CREATE DATABASE; an empty collation keeps the server default.
func CreateDatabaseSQL(name, collation string) (string, error) {
	if !ValidName(name) || collation != "" && !collationRe.MatchString(collation) {
		return "", ErrInvalidName
	}
	q := "CREATE DATABASE " + dialect.QuoteIdent(name)
	if collation != "" {
		q += " COLLATE " + collation
	}
	return q, nil
}

// DropDatabaseSQL builds DROP DATABASE.
func DropDatabaseSQL(name string) (string, error) {
	if !ValidName(name) {
		return "", ErrInvalidName
	}
	return "DROP DATABASE " + dialect.QuoteIdent(name), nil
}

// ValidName accepts any name MySQL accepts for a database or table: 1-64 characters, no NUL, no trailing space.
func ValidName(name string) bool {
	n := 0
	for _, r := range name {
		if r == 0 {
			return false
		}
		n++
	}
	return n >= 1 && n <= 64 && name[len(name)-1] != ' '
}

func queryStrings(ctx context.Context, conn *sql.Conn, q string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
