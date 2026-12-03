// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"strconv"
)

// ServerInfo is what the start page shows about the server and this connection.
// Every value is readable by any account; status counters are left at zero when hidden.
type ServerInfo struct {
	Version           string `json:"version"`
	Comment           string `json:"comment"`
	Hostname          string `json:"hostname"`
	Port              int    `json:"port"`
	Protocol          int    `json:"protocol"`
	User              string `json:"user"`
	Account           string `json:"account"`
	Charset           string `json:"charset"`
	Collation         string `json:"collation"`
	ConnectionCharset string `json:"connectionCharset"`
	TimeZone          string `json:"timeZone"`
	SystemTimeZone    string `json:"systemTimeZone"`
	SSLCipher         string `json:"sslCipher"`
	Uptime            int64  `json:"uptime"`
	Threads           int64  `json:"threads"`
	Questions         int64  `json:"questions"`
}

// Info reads ServerInfo on one connection, so the cipher is the one this session uses.
func Info(ctx context.Context, db *sql.DB) (ServerInfo, error) {
	var s ServerInfo
	cn, err := db.Conn(ctx)
	if err != nil {
		return s, err
	}
	defer cn.Close()
	err = cn.QueryRowContext(ctx, `SELECT @@version, @@version_comment, @@hostname, @@port, @@protocol_version, USER(), CURRENT_USER(),
		@@character_set_server, @@collation_server, @@character_set_connection, @@time_zone, @@system_time_zone`).
		Scan(&s.Version, &s.Comment, &s.Hostname, &s.Port, &s.Protocol, &s.User, &s.Account,
			&s.Charset, &s.Collation, &s.ConnectionCharset, &s.TimeZone, &s.SystemTimeZone)
	if err != nil {
		return s, err
	}
	status := func(q string) map[string]string {
		out := map[string]string{}
		rows, err := cn.QueryContext(ctx, q)
		if err != nil {
			// a server may hide status from an account; the page shows what it can
			return out
		}
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if rows.Scan(&k, &v) == nil {
				out[k] = v
			}
		}
		return out
	}
	s.SSLCipher = status("SHOW SESSION STATUS LIKE 'Ssl_cipher'")["Ssl_cipher"]
	g := status("SHOW GLOBAL STATUS WHERE Variable_name IN ('Uptime', 'Threads_connected', 'Questions')")
	s.Uptime, _ = strconv.ParseInt(g["Uptime"], 10, 64)
	s.Threads, _ = strconv.ParseInt(g["Threads_connected"], 10, 64)
	s.Questions, _ = strconv.ParseInt(g["Questions"], 10, 64)
	return s, nil
}
