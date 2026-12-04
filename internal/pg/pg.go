// SPDX-License-Identifier: GPL-3.0-or-later

// Package pg reads PostgreSQL databases, schemas, tables and their structure from the system catalogs, as the logged-in user.
package pg

import (
	"context"
	"database/sql"

	"github.com/stefanpejcic/gavran/internal/dialect"
	"github.com/stefanpejcic/gavran/internal/schema"
)

// DetectServer asks the server what it is.
func DetectServer(ctx context.Context, db *sql.DB) (dialect.Server, error) {
	var version string
	if err := db.QueryRowContext(ctx, "SELECT current_setting('server_version')").Scan(&version); err != nil {
		return dialect.Server{}, err
	}
	return dialect.ParsePostgres(version), nil
}

// Databases lists the databases the user may connect to, with their size. Templates are left out, and so are
// table counts: a connection only sees its own database, so they come when a database is opened.
func Databases(ctx context.Context, db *sql.DB) ([]schema.Database, error) {
	rows, err := db.QueryContext(ctx, `SELECT datname, pg_database_size(oid) FROM pg_database
		WHERE NOT datistemplate AND datallowconn AND has_database_privilege(datname, 'CONNECT') ORDER BY datname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.Database{}
	for rows.Next() {
		var d schema.Database
		if err := rows.Scan(&d.Name, &d.Size); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Tables lists tables, views and materialized views in every schema the user may use, system schemas left out.
// Row counts are the planner's estimates, unknown until the table was first analyzed.
func Tables(ctx context.Context, db *sql.DB) ([]schema.Table, error) {
	rows, err := db.QueryContext(ctx, `SELECT n.nspname, c.relname, c.relkind IN ('v', 'm'), c.reltuples::bigint,
			pg_relation_size(c.oid), pg_indexes_size(c.oid), COALESCE(obj_description(c.oid, 'pg_class'), '')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
			AND n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg\_toast%' AND n.nspname NOT LIKE 'pg\_temp\_%'
			AND has_schema_privilege(n.oid, 'USAGE')
		ORDER BY n.nspname = 'public' DESC, n.nspname, c.relname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.Table{}
	for rows.Next() {
		var t schema.Table
		var estimate int64
		if err := rows.Scan(&t.Schema, &t.Name, &t.View, &estimate, &t.DataSize, &t.IndexSize, &t.Comment); err != nil {
			return nil, err
		}
		if estimate >= 0 && !t.View {
			t.Rows = &estimate
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
