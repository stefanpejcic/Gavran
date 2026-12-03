// SPDX-License-Identifier: GPL-3.0-or-later

// Package dump streams databases out as SQL or CSV and reads them back, at constant memory.
package dump

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// Options choose what an SQL export holds.
type Options struct {
	Database  string
	Tables    []string // empty means every table and view
	Structure bool
	Data      bool
	Drop      bool // DROP TABLE IF EXISTS before each CREATE
	// Routines adds stored procedures, functions and events; only a whole-database export takes them
	Routines bool
	Version  string
}

// maxInsert keeps one INSERT well below the default max_allowed_packet.
const maxInsert = 1 << 20

var definerRe = regexp.MustCompile("DEFINER=(`[^`]*`|'[^']*'|[^ @]+)@(`[^`]*`|'[^']*'|[^ ]+) ")

// stripDefiner drops the DEFINER clause, so the dump restores under any account.
func stripDefiner(s string) string { return definerRe.ReplaceAllString(s, "") }

type object struct {
	name string
	view bool
}

// ExportSQL writes a dump that the mysql client can restore. It reads through one connection
// in a consistent snapshot, so the tables match each other.
func ExportSQL(ctx context.Context, db *sql.DB, srv dialect.Server, o Options, out io.Writer) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// timestamps are written in UTC and restored in UTC, as mysqldump does
	// with the dumped database as default, SHOW CREATE VIEW leaves same-database names unqualified,
	// so the dump restores into a database of any name
	for _, s := range []string{
		"USE " + dialect.QuoteIdent(o.Database),
		"SET SESSION time_zone = '+00:00'",
		"SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ",
		"START TRANSACTION WITH CONSISTENT SNAPSHOT",
	} {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "ROLLBACK") }()

	objects, err := listObjects(ctx, conn, o.Database, o.Tables)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(out, 64<<10)
	fmt.Fprintf(w, "-- Gavran %s SQL dump\n-- Server: %s\n-- Database: %s\n-- Date: %s\n\n",
		o.Version, srv.Name(), oneLine(o.Database), time.Now().UTC().Format(time.RFC3339))
	_, _ = w.WriteString("/*!40101 SET NAMES utf8mb4 */;\n" +
		"/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE, TIME_ZONE='+00:00' */;\n" +
		"/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;\n" +
		"/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;\n" +
		"/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;\n\n")

	for _, obj := range objects {
		if obj.view {
			continue
		}
		if o.Structure {
			if err := writeCreateTable(ctx, conn, w, o, obj.name); err != nil {
				return err
			}
		}
		if o.Data {
			if err := writeRows(ctx, conn, w, o.Database, obj.name); err != nil {
				return err
			}
		}
		if o.Structure {
			if err := writeTriggers(ctx, conn, w, o.Database, obj.name); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if o.Structure {
		if err := writeViews(ctx, conn, w, o, objects); err != nil {
			return err
		}
	}
	if o.Structure && o.Routines && len(o.Tables) == 0 {
		if err := writeRoutines(ctx, conn, w, o); err != nil {
			return err
		}
	}
	_, _ = w.WriteString("/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;\n" +
		"/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;\n" +
		"/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;\n" +
		"/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;\n\n-- Dump completed\n")
	return w.Flush()
}

// writeRoutines writes procedures, functions and events. One the account may run but not read
// comes back without its statement and is left out, as mysqldump leaves it out.
func writeRoutines(ctx context.Context, conn *sql.Conn, w *bufio.Writer, o Options) error {
	type item struct{ kind, name string }
	var items []item
	collect := func(q string) error {
		rows, err := conn.QueryContext(ctx, q, o.Database)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.kind, &it.name); err != nil {
				return err
			}
			items = append(items, it)
		}
		return rows.Err()
	}
	if err := collect("SELECT ROUTINE_TYPE, ROUTINE_NAME FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ? ORDER BY ROUTINE_TYPE, ROUTINE_NAME"); err != nil {
		return err
	}
	if err := collect("SELECT 'EVENT', EVENT_NAME FROM information_schema.EVENTS WHERE EVENT_SCHEMA = ? ORDER BY EVENT_NAME"); err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	_, _ = w.WriteString("DELIMITER ;;\n")
	for _, it := range items {
		//nolint:gosec // the kind comes from information_schema and the names are quoted by the one quoting helper
		rows, err := conn.QueryContext(ctx, "SHOW CREATE "+it.kind+" "+qualified(o.Database, it.name))
		if err != nil {
			return err
		}
		cols, _ := rows.Columns()
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		var create sql.NullString
		if rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				_ = rows.Close()
				return err
			}
			// the statement is the third column for routines and the fourth for events
			create = vals[2]
			if it.kind == "EVENT" {
				create = vals[3]
			}
		}
		_ = rows.Close()
		if !create.Valid || create.String == "" {
			continue
		}
		if o.Drop {
			_, _ = w.WriteString("DROP " + it.kind + " IF EXISTS " + dialect.QuoteIdent(it.name) + ";;\n")
		}
		_, _ = w.WriteString(unqualify(stripDefiner(create.String), o.Database) + ";;\n")
	}
	_, _ = w.WriteString("DELIMITER ;\n\n")
	return nil
}

func oneLine(s string) string { return strings.NewReplacer("\n", " ", "\r", " ").Replace(s) }

func listObjects(ctx context.Context, conn *sql.Conn, database string, only []string) ([]object, error) {
	rows, err := conn.QueryContext(ctx, "SELECT TABLE_NAME, TABLE_TYPE = 'VIEW' FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME", database)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	want := map[string]bool{}
	for _, t := range only {
		want[t] = true
	}
	var out []object
	for rows.Next() {
		var obj object
		if err := rows.Scan(&obj.name, &obj.view); err != nil {
			return nil, err
		}
		if len(want) == 0 || want[obj.name] {
			out = append(out, obj)
			delete(want, obj.name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for t := range want {
		return nil, fmt.Errorf("%w: %s", ErrUnknownTable, t)
	}
	return out, nil
}

// ErrUnknownTable is returned when an export names a table the database does not have.
var ErrUnknownTable = fmt.Errorf("dump: unknown table")

func qualified(db, t string) string { return dialect.QuoteIdent(db) + "." + dialect.QuoteIdent(t) }

func writeCreateTable(ctx context.Context, conn *sql.Conn, w *bufio.Writer, o Options, table string) error {
	var name, create string
	//nolint:gosec // identifiers are quoted
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE "+qualified(o.Database, table)).Scan(&name, &create); err != nil {
		return err
	}
	fmt.Fprintf(w, "--\n-- Table %s\n--\n\n", oneLine(table))
	if o.Drop {
		_, _ = w.WriteString("DROP TABLE IF EXISTS " + dialect.QuoteIdent(table) + ";\n")
	}
	_, _ = w.WriteString(create + ";\n\n")
	return nil
}

func writeTriggers(ctx context.Context, conn *sql.Conn, w *bufio.Writer, database, table string) error {
	trs, err := triggerNames(ctx, conn, database, table)
	if err != nil || len(trs) == 0 {
		return err
	}
	_, _ = w.WriteString("DELIMITER ;;\n")
	for _, tr := range trs {
		rows, err := conn.QueryContext(ctx, "SHOW CREATE TRIGGER "+qualified(database, tr))
		if err != nil {
			return err
		}
		cols, _ := rows.Columns()
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		var create string
		if rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				_ = rows.Close()
				return err
			}
			// the statement is the third column on both servers
			create = vals[2].String
		}
		_ = rows.Close()
		_, _ = w.WriteString(unqualify(stripDefiner(create), database) + ";;\n")
	}
	_, _ = w.WriteString("DELIMITER ;\n\n")
	return nil
}

func triggerNames(ctx context.Context, conn *sql.Conn, database, table string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, "SELECT TRIGGER_NAME FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA = ? AND EVENT_OBJECT_TABLE = ? ORDER BY ACTION_ORDER, TRIGGER_NAME", database, table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// writeViews emits views so that a view comes after the views it reads from.
func writeViews(ctx context.Context, conn *sql.Conn, w *bufio.Writer, o Options, objects []object) error {
	defs := map[string]string{}
	var pending []string
	for _, obj := range objects {
		if !obj.view {
			continue
		}
		var name, create, cs, coll string
		//nolint:gosec // identifiers are quoted
		if err := conn.QueryRowContext(ctx, "SHOW CREATE VIEW "+qualified(o.Database, obj.name)).Scan(&name, &create, &cs, &coll); err != nil {
			return err
		}
		defs[obj.name] = stripDefiner(create)
		pending = append(pending, obj.name)
	}
	for len(pending) > 0 {
		progress := false
		for i := 0; i < len(pending); i++ {
			v := pending[i]
			blocked := false
			for _, other := range pending {
				if other != v && strings.Contains(defs[v], dialect.QuoteIdent(other)) {
					blocked = true
					break
				}
			}
			if blocked && len(pending) > 1 {
				continue
			}
			fmt.Fprintf(w, "--\n-- View %s\n--\n\n", oneLine(v))
			if o.Drop {
				_, _ = w.WriteString("DROP VIEW IF EXISTS " + dialect.QuoteIdent(v) + ";\n")
			}
			_, _ = w.WriteString(defs[v] + ";\n\n")
			pending = append(pending[:i], pending[i+1:]...)
			i--
			progress = true
		}
		if !progress {
			// a cycle cannot exist between views, but never loop forever on a wrong guess
			pending[0], pending = pending[len(pending)-1], pending[:len(pending)-1]
		}
	}
	return nil
}

// selectColumns reads every stored column whole; spatial values travel as their internal bytes in hex.
func dataColumns(ctx context.Context, conn *sql.Conn, database, table string) ([]schema.Column, error) {
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, DATA_TYPE, EXTRA FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, database, table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []schema.Column
	for rows.Next() {
		var c schema.Column
		if err := rows.Scan(&c.Name, &c.DataType, &c.Extra); err != nil {
			return nil, err
		}
		extra := strings.ToUpper(c.Extra)
		c.Generated = strings.Contains(extra, "VIRTUAL") || strings.Contains(extra, "STORED") || strings.Contains(extra, "PERSISTENT")
		c.Kind = schema.Kind(c.DataType)
		out = append(out, c)
	}
	return out, rows.Err()
}

func writeRows(ctx context.Context, conn *sql.Conn, w *bufio.Writer, database, table string) error {
	return writeRowsWhere(ctx, conn, w, database, table, "", nil)
}

func writeRowsWhere(ctx context.Context, conn *sql.Conn, w *bufio.Writer, database, table, where string, args []any) error {
	all, err := dataColumns(ctx, conn, database, table)
	if err != nil {
		return err
	}
	var cols []schema.Column
	var names []string
	for _, c := range all {
		if !c.Generated {
			cols = append(cols, c)
			names = append(names, dialect.QuoteIdent(c.Name))
		}
	}
	if len(cols) == 0 {
		return nil
	}
	list := strings.Join(names, ", ")
	//nolint:gosec // identifiers are quoted
	q := "SELECT " + list + " FROM " + qualified(database, table)
	if where != "" {
		q += " WHERE " + where
	}
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	raw := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	head := "INSERT INTO " + dialect.QuoteIdent(table) + " (" + list + ") VALUES\n"
	var stmt strings.Builder
	n := 0
	flush := func() {
		if n > 0 {
			_, _ = w.WriteString(stmt.String())
			_, _ = w.WriteString(";\n")
			stmt.Reset()
			n = 0
		}
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if n == 0 {
			stmt.WriteString(head)
		} else {
			stmt.WriteString(",\n")
		}
		stmt.WriteByte('(')
		for i, b := range raw {
			if i > 0 {
				stmt.WriteString(", ")
			}
			kind := cols[i].Kind
			if strings.EqualFold(cols[i].DataType, "year") {
				// '0000' quoted would restore as 2000
				kind = "number"
			}
			stmt.WriteString(Literal(kind, b))
		}
		stmt.WriteByte(')')
		n++
		if stmt.Len() >= maxInsert {
			flush()
		}
	}
	flush()
	if err := rows.Err(); err != nil {
		return err
	}
	_, _ = w.WriteString("\n")
	return nil
}

// Literal writes one value for an INSERT: numbers bare, bytes as hex, text quoted.
func Literal(kind string, b []byte) string {
	if b == nil {
		return "NULL"
	}
	switch kind {
	case "number":
		return string(b)
	case "binary", "bit", "spatial":
		if len(b) == 0 {
			return "''"
		}
		return "0x" + hex.EncodeToString(b)
	}
	return dialect.QuoteString(string(b))
}

// ExportInserts writes the matching rows of one table as INSERT statements, without the dump header.
func ExportInserts(ctx context.Context, db *sql.DB, database, table, where string, args []any, out io.Writer) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "SET SESSION time_zone = '+00:00'"); err != nil {
		return err
	}
	w := bufio.NewWriterSize(out, 64<<10)
	if err := writeRowsWhere(ctx, conn, w, database, table, where, args); err != nil {
		return err
	}
	return w.Flush()
}

// unqualify drops the source database from the head of a trigger, routine or event statement.
// MariaDB keeps the statement as it was typed, so `db`.`name` there would restore into the source.
func unqualify(stmt, database string) string {
	prefix := dialect.QuoteIdent(database) + "."
	end := len(stmt)
	for _, stop := range []string{" FOR EACH ROW", " ON SCHEDULE", "("} {
		if i := strings.Index(stmt, stop); i >= 0 && i < end {
			end = i
		}
	}
	return strings.ReplaceAll(stmt[:end], prefix, "") + stmt[end:]
}
