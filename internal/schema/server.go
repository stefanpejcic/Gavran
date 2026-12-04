// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"errors"

	"github.com/stefanpejcic/gavran/internal/dialect"
)

// Listing is a server list as columns and rows of text, read with the user's own account,
// so the server decides how much of it they see.
type Listing struct {
	Columns []string    `json:"columns"`
	Rows    [][]*string `json:"rows"`
}

// ErrUnknownListing is returned for a listing ServerListing does not know.
var ErrUnknownListing = errors.New("schema: unknown listing")

// ShowStatement picks the statement for a named listing, in the spelling this server takes.
func ShowStatement(srv dialect.Server, what string) (string, error) {
	if srv.IsPostgres() {
		if q, ok := pgListings[what]; ok {
			return q, nil
		}
		return "", ErrUnknownListing
	}
	maria := srv.Flavor == dialect.MariaDB
	switch what {
	case "processes":
		return "SHOW FULL PROCESSLIST", nil
	case "variables":
		return "SHOW GLOBAL VARIABLES", nil
	case "status":
		return "SHOW GLOBAL STATUS", nil
	case "charsets":
		return "SHOW CHARACTER SET", nil
	case "collations":
		return "SHOW COLLATION", nil
	case "engines":
		return "SHOW ENGINES", nil
	case "plugins":
		return "SHOW PLUGINS", nil
	case "binlogs":
		return "SHOW BINARY LOGS", nil
	case "primary":
		// MySQL 8.4 dropped SHOW MASTER STATUS for SHOW BINARY LOG STATUS
		if !maria && srv.AtLeast(8, 4) {
			return "SHOW BINARY LOG STATUS", nil
		}
		return "SHOW MASTER STATUS", nil
	case "replica":
		if maria && !srv.AtLeast(10, 5) || !maria && !srv.AtLeast(8, 0) {
			return "SHOW SLAVE STATUS", nil
		}
		if !maria && srv.Major == 8 && srv.Minor == 0 && srv.Patch < 22 {
			return "SHOW SLAVE STATUS", nil
		}
		return "SHOW REPLICA STATUS", nil
	}
	return "", ErrUnknownListing
}

// Show runs a listing statement and returns every column as text.
func Show(ctx context.Context, db *sql.DB, stmt string, args ...any) (Listing, error) {
	rows, err := db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return Listing{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return Listing{}, err
	}
	out := Listing{Columns: cols, Rows: [][]*string{}}
	raw := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return Listing{}, err
		}
		row := make([]*string, len(cols))
		for i, b := range raw {
			if b != nil {
				s := string(b)
				row[i] = &s
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, rows.Err()
}

// pgListings are PostgreSQL's server lists. Processes keep MySQL's column names where they mean the
// same, so the page and its cancel and terminate buttons work alike; the first column is the pid.
var pgListings = map[string]string{
	"processes": `SELECT pid AS "Id", usename AS "User", COALESCE(host(client_addr), 'local') AS "Host", datname AS "db",
		COALESCE(state, backend_type) AS "Command", COALESCE(EXTRACT(EPOCH FROM now() - COALESCE(query_start, backend_start))::bigint, 0) AS "Time",
		wait_event AS "State", query AS "Info", application_name AS "Application"
		FROM pg_stat_activity WHERE backend_type = 'client backend' ORDER BY pid`,
	"variables": `SELECT name AS "Variable_name", setting || COALESCE(' ' || unit, '') AS "Value", category AS "Category", short_desc AS "Description"
		FROM pg_settings ORDER BY name`,
	"status": `SELECT s.key AS "Variable_name", s.value AS "Value" FROM pg_stat_database d, jsonb_each_text(to_jsonb(d)) s
		WHERE d.datname = current_database() ORDER BY s.key`,
	"overview": `SELECT pg_postmaster_start_time()::text AS started, EXTRACT(EPOCH FROM now() - pg_postmaster_start_time())::bigint AS uptime,
		version() AS version, (SELECT count(*) FROM pg_stat_activity WHERE backend_type = 'client backend') AS connections,
		(SELECT count(*) FROM pg_stat_activity WHERE backend_type = 'client backend' AND state = 'active') AS active,
		current_setting('max_connections') AS max_connections, sum(xact_commit) AS commits, sum(xact_rollback) AS rollbacks,
		sum(blks_hit) AS blks_hit, sum(blks_read) AS blks_read, sum(tup_returned) AS tup_returned, sum(tup_fetched) AS tup_fetched,
		sum(tup_inserted) AS tup_inserted, sum(tup_updated) AS tup_updated, sum(tup_deleted) AS tup_deleted, sum(deadlocks) AS deadlocks,
		sum(temp_bytes) AS temp_bytes FROM pg_stat_database`,
	"collations": `SELECT collname AS "Collation", CASE collprovider WHEN 'c' THEN 'libc' WHEN 'i' THEN 'icu' WHEN 'b' THEN 'builtin' ELSE 'default' END AS "Provider",
		COALESCE(collcollate, '') AS "Collate", COALESCE(collctype, '') AS "Ctype", collnamespace::regnamespace::text AS "Schema"
		FROM pg_collation ORDER BY collname`,
	"plugins": `SELECT name AS "Name", COALESCE(installed_version, '') AS "Installed", default_version AS "Available", comment AS "Comment"
		FROM pg_available_extensions ORDER BY installed_version IS NULL, name`,
	"primary": `SELECT pid, usename, application_name, client_addr::text, state, sent_lsn::text, write_lsn::text, flush_lsn::text, replay_lsn::text, sync_state
		FROM pg_stat_replication`,
	"replica": `SELECT status, sender_host, sender_port, slot_name, latest_end_lsn::text, last_msg_receipt_time::text FROM pg_stat_wal_receiver`,
}
