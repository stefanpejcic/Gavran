// SPDX-License-Identifier: GPL-3.0-or-later

package dump

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// A PostgreSQL dump restores with psql or Gavran's import into an empty database: schemas, enum types,
// sequences and functions first, then each table and its rows, then constraints, indexes, foreign keys,
// triggers and views, so rows load without checks and in any order. Rows are INSERTs with every value
// a quoted literal, which PostgreSQL casts to the column's type.

type pgRel struct {
	oid    uint32
	schema string
	name   string
	kind   string
}

func (r pgRel) qualified() string { return pgName(r.schema, r.name) }

func pgName(nsp, name string) string {
	return dialect.QuoteIdentPG(nsp) + "." + dialect.QuoteIdentPG(name)
}

// ExportSQLPG writes a database, or the tables o.Tables names (schema.table, or a bare name in public), as SQL.
func ExportSQLPG(ctx context.Context, db *sql.DB, srv dialect.Server, o Options, out io.Writer) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// one snapshot for the whole dump, dates written in UTC
	for _, s := range []string{"BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY", "SET LOCAL TIME ZONE 'UTC'"} {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			return err
		}
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "ROLLBACK") }()

	rels, err := pgRelations(ctx, conn, o.Tables)
	if err != nil {
		return err
	}
	whole := len(o.Tables) == 0
	w := bufio.NewWriterSize(out, 64<<10)
	fmt.Fprintf(w, "-- Gavran %s SQL dump\n-- Server: %s\n-- Database: %s\n-- Date: %s\n\n",
		o.Version, srv.Name(), oneLine(o.Database), time.Now().UTC().Format(time.RFC3339))
	_, _ = w.WriteString("SET client_encoding = 'UTF8';\nSET standard_conforming_strings = on;\nSET check_function_bodies = false;\nSET client_min_messages = warning;\n\n")

	var tables, views []pgRel
	for _, r := range rels {
		if r.kind == "v" || r.kind == "m" {
			views = append(views, r)
		} else {
			tables = append(tables, r)
		}
	}
	if o.Structure {
		if o.Drop {
			for i := len(views) - 1; i >= 0; i-- {
				fmt.Fprintf(w, "DROP %s IF EXISTS %s CASCADE;\n", pgKindWord(views[i].kind), views[i].qualified())
			}
			for _, t := range tables {
				fmt.Fprintf(w, "DROP TABLE IF EXISTS %s CASCADE;\n", t.qualified())
			}
			_, _ = w.WriteString("\n")
		}
		if err := pgWriteSchemas(ctx, conn, w, rels, whole); err != nil {
			return err
		}
		if err := pgWriteEnums(ctx, conn, w, rels, whole, o.Drop); err != nil {
			return err
		}
		if err := pgWriteSequences(ctx, conn, w, rels, whole); err != nil {
			return err
		}
		if err := pgWriteFunctions(ctx, conn, w, rels, whole && o.Routines); err != nil {
			return err
		}
	}
	for _, t := range tables {
		if o.Structure {
			if err := pgWriteCreateTable(ctx, conn, w, t); err != nil {
				return err
			}
		}
		if o.Data {
			if err := pgWriteRows(ctx, conn, w, t, "", nil); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if o.Data {
		if err := pgWriteSequenceValues(ctx, conn, w, rels, whole); err != nil {
			return err
		}
	}
	if o.Structure {
		for _, step := range []func(context.Context, *sql.Conn, *bufio.Writer, []pgRel) error{pgWriteConstraints, pgWriteIndexes, pgWriteForeignKeys, pgWriteTriggers} {
			if err := step(ctx, conn, w, tables); err != nil {
				return err
			}
		}
		if err := pgWriteViews(ctx, conn, w, views, o.Data); err != nil {
			return err
		}
	}
	_, _ = w.WriteString("-- Dump completed\n")
	return w.Flush()
}

func pgKindWord(kind string) string {
	switch kind {
	case "v":
		return "VIEW"
	case "m":
		return "MATERIALIZED VIEW"
	}
	return "TABLE"
}

// userSchemas leaves out the system schemas and those of extensions.
const userSchemas = `n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema'
	AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_namespace'::regclass AND d.objid = n.oid AND d.deptype = 'e')`

// pgRelations lists the tables, views and materialized views to dump, in creation order; partitions
// are left out, their rows come with the partitioned table.
func pgRelations(ctx context.Context, conn *sql.Conn, only []string) ([]pgRel, error) {
	rows, err := conn.QueryContext(ctx, `SELECT c.oid, n.nspname, c.relname, c.relkind FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'v', 'm') AND NOT c.relispartition AND `+userSchemas+`
		AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
		AND has_table_privilege(c.oid, 'SELECT') ORDER BY c.oid`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var all []pgRel
	for rows.Next() {
		var r pgRel
		if err := rows.Scan(&r.oid, &r.schema, &r.name, &r.kind); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(only) == 0 {
		return all, nil
	}
	var out []pgRel
	for _, name := range only {
		nsp, table, ok := strings.Cut(name, ".")
		if !ok {
			nsp, table = "public", name
		}
		i := slices.IndexFunc(all, func(r pgRel) bool { return r.schema == nsp && r.name == table })
		if i < 0 {
			// a table name with a dot in it, in public
			i = slices.IndexFunc(all, func(r pgRel) bool { return r.schema == "public" && r.name == name })
		}
		if i < 0 {
			return nil, ErrUnknownTable
		}
		out = append(out, all[i])
	}
	slices.SortFunc(out, func(a, b pgRel) int { return int(a.oid) - int(b.oid) })
	return out, nil
}

func oids(rels []pgRel) string {
	s := make([]string, len(rels))
	for i, r := range rels {
		s[i] = fmt.Sprint(r.oid)
	}
	return "{" + strings.Join(s, ",") + "}"
}

// queryStrings runs a query whose rows are one text column each.
func queryStrings(ctx context.Context, conn *sql.Conn, q string, args ...any) ([]string, error) {
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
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

func writeStatements(w *bufio.Writer, stmts []string) {
	for _, s := range stmts {
		_, _ = w.WriteString(s + ";\n")
	}
	if len(stmts) > 0 {
		_, _ = w.WriteString("\n")
	}
}

func pgWriteSchemas(ctx context.Context, conn *sql.Conn, w *bufio.Writer, rels []pgRel, whole bool) error {
	var names []string
	if whole {
		var err error
		if names, err = queryStrings(ctx, conn, `SELECT n.nspname FROM pg_namespace n WHERE `+userSchemas+` AND n.nspname <> 'public' ORDER BY n.nspname`); err != nil {
			return err
		}
	} else {
		for _, r := range rels {
			if r.schema != "public" && !slices.Contains(names, r.schema) {
				names = append(names, r.schema)
			}
		}
	}
	stmts := make([]string, len(names))
	for i, n := range names {
		stmts[i] = "CREATE SCHEMA IF NOT EXISTS " + dialect.QuoteIdentPG(n)
	}
	writeStatements(w, stmts)
	return nil
}

// pgWriteEnums writes the enum types of the database, or those the dumped tables use.
func pgWriteEnums(ctx context.Context, conn *sql.Conn, w *bufio.Writer, rels []pgRel, whole, drop bool) error {
	filter := `AND t.oid IN (SELECT a.atttypid FROM pg_attribute a WHERE a.attrelid = ANY($1::oid[]) AND a.attnum > 0
		UNION SELECT e.typelem FROM pg_attribute a JOIN pg_type e ON e.oid = a.atttypid WHERE a.attrelid = ANY($1::oid[]) AND a.attnum > 0)`
	args := []any{oids(rels)}
	if whole {
		filter, args = "", nil
	}
	rows, err := conn.QueryContext(ctx, `SELECT n.nspname, t.typname, array_to_string(ARRAY(SELECT quote_literal(e.enumlabel) FROM pg_enum e WHERE e.enumtypid = t.oid ORDER BY e.enumsortorder), ', ')
		FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
		WHERE t.typtype = 'e' AND `+userSchemas+` `+filter+` ORDER BY t.oid`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var stmts []string
	for rows.Next() {
		var nsp, name, labels string
		if err := rows.Scan(&nsp, &name, &labels); err != nil {
			return err
		}
		if drop {
			stmts = append(stmts, "DROP TYPE IF EXISTS "+pgName(nsp, name)+" CASCADE")
		}
		stmts = append(stmts, "CREATE TYPE "+pgName(nsp, name)+" AS ENUM ("+labels+")")
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeStatements(w, stmts)
	return nil
}

// pgSequenceFilter picks the sequences to dump: all but identity columns' own, or those the dumped tables own.
func pgSequenceFilter(rels []pgRel, whole bool) (string, []any) {
	notIdentity := `NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'i')`
	if whole {
		return notIdentity, nil
	}
	return notIdentity + ` AND EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
		AND d.deptype = 'a' AND d.refobjid = ANY($1::oid[]))`, []any{oids(rels)}
}

func pgWriteSequences(ctx context.Context, conn *sql.Conn, w *bufio.Writer, rels []pgRel, whole bool) error {
	filter, args := pgSequenceFilter(rels, whole)
	stmts, err := queryStrings(ctx, conn, `SELECT 'CREATE SEQUENCE IF NOT EXISTS ' || quote_ident(n.nspname) || '.' || quote_ident(c.relname)
			|| ' AS ' || format_type(s.seqtypid, NULL) || ' INCREMENT BY ' || s.seqincrement || ' MINVALUE ' || s.seqmin
			|| ' MAXVALUE ' || s.seqmax || ' START WITH ' || s.seqstart || ' CACHE ' || s.seqcache || CASE WHEN s.seqcycle THEN ' CYCLE' ELSE '' END
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace JOIN pg_sequence s ON s.seqrelid = c.oid
		WHERE c.relkind = 'S' AND `+userSchemas+` AND `+filter+` ORDER BY c.oid`, args...)
	if err != nil {
		return err
	}
	writeStatements(w, stmts)
	return nil
}

// pgWriteSequenceValues sets each sequence where it was, and ties serial sequences to their columns.
func pgWriteSequenceValues(ctx context.Context, conn *sql.Conn, w *bufio.Writer, rels []pgRel, whole bool) error {
	filter, args := pgSequenceFilter(rels, whole)
	//nolint:gosec // the filters are constant SQL; values are placeholders
	rows, err := conn.QueryContext(ctx, `SELECT n.nspname, c.relname, COALESCE((SELECT quote_ident(tn.nspname) || '.' || quote_ident(t.relname) || '.' || quote_ident(a.attname)
			FROM pg_depend d JOIN pg_class t ON t.oid = d.refobjid JOIN pg_namespace tn ON tn.oid = t.relnamespace
			JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = d.refobjsubid
			WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'a' AND d.refobjsubid > 0 LIMIT 1), '')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind = 'S' AND `+userSchemas+` AND has_table_privilege(c.oid, 'SELECT') AND `+filter+` ORDER BY c.oid`, args...)
	if err != nil {
		return err
	}
	type seq struct{ nsp, name, owner string }
	var seqs []seq
	for rows.Next() {
		var s seq
		if err := rows.Scan(&s.nsp, &s.name, &s.owner); err != nil {
			_ = rows.Close()
			return err
		}
		seqs = append(seqs, s)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var stmts []string
	for _, s := range seqs {
		var last string
		var called bool
		//nolint:gosec // the sequence name is quoted
		if err := conn.QueryRowContext(ctx, "SELECT last_value::text, is_called FROM "+pgName(s.nsp, s.name)).Scan(&last, &called); err != nil {
			return err
		}
		if s.owner != "" {
			stmts = append(stmts, "ALTER SEQUENCE "+pgName(s.nsp, s.name)+" OWNED BY "+s.owner)
		}
		stmts = append(stmts, fmt.Sprintf("SELECT pg_catalog.setval(%s, %s, %t)", dialect.QuotePG(pgName(s.nsp, s.name)), last, called))
	}
	writeStatements(w, stmts)
	return nil
}

// pgWriteFunctions writes the database's functions and procedures when all is wanted, otherwise
// only those the dumped tables' triggers call.
func pgWriteFunctions(ctx context.Context, conn *sql.Conn, w *bufio.Writer, rels []pgRel, all bool) error {
	filter := `p.oid IN (SELECT t.tgfoid FROM pg_trigger t WHERE NOT t.tgisinternal AND t.tgrelid = ANY($1::oid[]))`
	args := []any{oids(rels)}
	if all {
		filter, args = "TRUE", nil
	}
	defs, err := queryStrings(ctx, conn, `SELECT pg_get_functiondef(p.oid) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE p.prokind IN ('f', 'p') AND `+userSchemas+`
		AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
		AND `+filter+` ORDER BY p.oid`, args...)
	if err != nil {
		return err
	}
	for _, d := range defs {
		_, _ = w.WriteString(strings.TrimRight(d, "\n ") + ";\n\n")
	}
	return nil
}

type pgColumn struct {
	name, def string
	generated bool
	identity  string
}

func pgColumns(ctx context.Context, conn *sql.Conn, t pgRel) ([]pgColumn, error) {
	rows, err := conn.QueryContext(ctx, `SELECT a.attname, quote_ident(a.attname) || ' ' || format_type(a.atttypid, a.atttypmod)
			|| CASE WHEN a.attcollation <> ty.typcollation AND co.collname IS NOT NULL THEN ' COLLATE ' || quote_ident(co.collname) ELSE '' END
			|| CASE WHEN a.attgenerated = 's' THEN ' GENERATED ALWAYS AS (' || pg_get_expr(d.adbin, d.adrelid) || ') STORED'
				WHEN a.attidentity = 'a' THEN ' GENERATED ALWAYS AS IDENTITY'
				WHEN a.attidentity = 'd' THEN ' GENERATED BY DEFAULT AS IDENTITY'
				WHEN d.adbin IS NOT NULL THEN ' DEFAULT ' || pg_get_expr(d.adbin, d.adrelid) ELSE '' END
			|| CASE WHEN a.attnotnull THEN ' NOT NULL' ELSE '' END,
			a.attgenerated = 's', a.attidentity::text
		FROM pg_attribute a JOIN pg_type ty ON ty.oid = a.atttypid
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		LEFT JOIN pg_collation co ON co.oid = a.attcollation
		WHERE a.attrelid = $1 AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, t.oid)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []pgColumn
	for rows.Next() {
		var c pgColumn
		if err := rows.Scan(&c.name, &c.def, &c.generated, &c.identity); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func pgWriteCreateTable(ctx context.Context, conn *sql.Conn, w *bufio.Writer, t pgRel) error {
	cols, err := pgColumns(ctx, conn, t)
	if err != nil {
		return err
	}
	defs := make([]string, len(cols))
	for i, c := range cols {
		defs[i] = c.def
	}
	fmt.Fprintf(w, "--\n-- Table %s\n--\n\nCREATE TABLE %s (\n  %s\n);\n", oneLine(t.schema+"."+t.name), t.qualified(), strings.Join(defs, ",\n  "))
	comments, err := queryStrings(ctx, conn, `SELECT 'COMMENT ON TABLE ' || $2 || ' IS ' || quote_literal(d.description) FROM pg_description d
			WHERE d.classoid = 'pg_class'::regclass AND d.objoid = $1 AND d.objsubid = 0
		UNION ALL SELECT 'COMMENT ON COLUMN ' || $2 || '.' || quote_ident(a.attname) || ' IS ' || quote_literal(d.description)
			FROM pg_description d JOIN pg_attribute a ON a.attrelid = d.objoid AND a.attnum = d.objsubid
			WHERE d.classoid = 'pg_class'::regclass AND d.objoid = $1 AND d.objsubid > 0`, t.oid, t.qualified())
	if err != nil {
		return err
	}
	writeStatements(w, comments)
	if len(comments) == 0 {
		_, _ = w.WriteString("\n")
	}
	return nil
}

// pgWriteRows writes a table's rows as INSERTs of up to about maxInsert bytes each; generated columns are left out.
func pgWriteRows(ctx context.Context, conn *sql.Conn, w *bufio.Writer, t pgRel, where string, args []any) error {
	cols, err := pgColumns(ctx, conn, t)
	if err != nil {
		return err
	}
	var names, texts []string
	overriding := ""
	for _, c := range cols {
		if c.generated {
			continue
		}
		names = append(names, dialect.QuoteIdentPG(c.name))
		// every value read as its text form, which bytea gives as \x hex rather than raw bytes
		texts = append(texts, dialect.QuoteIdentPG(c.name)+"::text")
		if c.identity == "a" {
			overriding = " OVERRIDING SYSTEM VALUE"
		}
	}
	if len(names) == 0 {
		return nil
	}
	list := strings.Join(names, ", ")
	q := "SELECT " + strings.Join(texts, ", ") + " FROM " + t.qualified()
	if where != "" {
		q += " WHERE " + where
	}
	//nolint:gosec // identifiers are quoted and values are placeholders
	rows, err := conn.QueryContext(ctx, dialect.Dollar(q), args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	head := "INSERT INTO " + t.qualified() + " (" + list + ")" + overriding + " VALUES\n"
	raw := make([]sql.NullString, len(names))
	ptrs := make([]any, len(names))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	var b strings.Builder
	n := 0
	flush := func() {
		if n > 0 {
			_, _ = w.WriteString(head + b.String() + ";\n")
			b.Reset()
			n = 0
		}
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if n > 0 {
			b.WriteString(",\n")
		}
		b.WriteString("(")
		for i, v := range raw {
			if i > 0 {
				b.WriteString(", ")
			}
			if v.Valid {
				b.WriteString(dialect.QuotePG(v.String))
			} else {
				b.WriteString("NULL")
			}
		}
		b.WriteString(")")
		n++
		if b.Len() > maxInsert {
			flush()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	flush()
	_, _ = w.WriteString("\n")
	return nil
}

func pgConstraintStatements(ctx context.Context, conn *sql.Conn, tables []pgRel, types string) ([]string, error) {
	if len(tables) == 0 {
		return nil, nil
	}
	return queryStrings(ctx, conn, `SELECT 'ALTER TABLE ONLY ' || quote_ident(n.nspname) || '.' || quote_ident(c.relname)
			|| ' ADD CONSTRAINT ' || quote_ident(con.conname) || ' ' || pg_get_constraintdef(con.oid)
		FROM pg_constraint con JOIN pg_class c ON c.oid = con.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE con.conrelid = ANY($1::oid[]) AND con.contype = ANY($2::"char"[]) AND con.conislocal
		ORDER BY c.oid, con.contype DESC, con.conname`, oids(tables), types)
}

func pgWriteConstraints(ctx context.Context, conn *sql.Conn, w *bufio.Writer, tables []pgRel) error {
	stmts, err := pgConstraintStatements(ctx, conn, tables, "{p,u,c,x}")
	if err != nil {
		return err
	}
	writeStatements(w, stmts)
	return nil
}

func pgWriteForeignKeys(ctx context.Context, conn *sql.Conn, w *bufio.Writer, tables []pgRel) error {
	stmts, err := pgConstraintStatements(ctx, conn, tables, "{f}")
	if err != nil {
		return err
	}
	writeStatements(w, stmts)
	return nil
}

// pgWriteIndexes writes the indexes that no constraint stands behind.
func pgWriteIndexes(ctx context.Context, conn *sql.Conn, w *bufio.Writer, tables []pgRel) error {
	if len(tables) == 0 {
		return nil
	}
	stmts, err := queryStrings(ctx, conn, `SELECT pg_get_indexdef(i.indexrelid) FROM pg_index i
		WHERE i.indrelid = ANY($1::oid[]) AND NOT EXISTS (SELECT 1 FROM pg_constraint con WHERE con.conindid = i.indexrelid)
		ORDER BY i.indrelid, i.indexrelid`, oids(tables))
	if err != nil {
		return err
	}
	writeStatements(w, stmts)
	return nil
}

func pgWriteTriggers(ctx context.Context, conn *sql.Conn, w *bufio.Writer, tables []pgRel) error {
	if len(tables) == 0 {
		return nil
	}
	stmts, err := queryStrings(ctx, conn, `SELECT pg_get_triggerdef(t.oid) FROM pg_trigger t
		WHERE t.tgrelid = ANY($1::oid[]) AND NOT t.tgisinternal ORDER BY t.tgrelid, t.tgname`, oids(tables))
	if err != nil {
		return err
	}
	writeStatements(w, stmts)
	return nil
}

func pgWriteViews(ctx context.Context, conn *sql.Conn, w *bufio.Writer, views []pgRel, data bool) error {
	for _, v := range views {
		var def string
		if err := conn.QueryRowContext(ctx, "SELECT pg_get_viewdef($1::oid, true)", v.oid).Scan(&def); err != nil {
			return err
		}
		def = strings.TrimRight(strings.TrimSpace(def), ";")
		if v.kind == "m" {
			with := " WITH NO DATA"
			if data {
				with = " WITH DATA"
			}
			fmt.Fprintf(w, "CREATE MATERIALIZED VIEW %s AS\n%s%s;\n\n", v.qualified(), def, with)
			continue
		}
		fmt.Fprintf(w, "CREATE VIEW %s AS\n%s;\n\n", v.qualified(), def)
	}
	return nil
}

// ExportInsertsPG writes the rows of one table that match a condition built from placeholders as INSERTs.
func ExportInsertsPG(ctx context.Context, db *sql.DB, nsp, table, where string, args []any, out io.Writer) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "SET TIME ZONE 'UTC'"); err != nil {
		return err
	}
	t := pgRel{schema: nsp, name: table}
	if err := conn.QueryRowContext(ctx, "SELECT $1::regclass::oid", t.qualified()).Scan(&t.oid); err != nil {
		return err
	}
	w := bufio.NewWriterSize(out, 64<<10)
	if err := pgWriteRows(ctx, conn, w, t, where, args); err != nil {
		return err
	}
	return w.Flush()
}
