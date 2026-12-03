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
