// SPDX-License-Identifier: GPL-3.0-or-later

package demopg

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"net"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// fake answers every query with one row holding "database/user".
type fake struct{ queries int }

func (f *fake) Start(_, user string) error {
	if user == "nobody" {
		return &StartError{Code: "28000", Message: `role "nobody" does not exist`}
	}
	return nil
}

func msg(kind byte, body string) []byte {
	b := binary.BigEndian.AppendUint32([]byte{kind}, uint32(len(body)+4)) //nolint:gosec // test strings
	return append(b, body...)
}

func (f *fake) Exec(database, user string, _ []byte) ([]byte, error) {
	f.queries++
	v := database + "/" + user
	var out []byte
	out = append(out, msg('T', "\x00\x01who\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x19\xff\xff\xff\xff\xff\xff\x00\x00")...)
	out = append(out, msg('D', "\x00\x01\x00\x00\x00"+string(rune(len(v)))+v)...)
	out = append(out, msg('C', "SELECT 1\x00")...)
	return append(out, msg('Z', "I")...), nil
}

func open(t *testing.T, f *fake, user string) *sql.DB {
	t.Helper()
	cfg, err := pgx.ParseConfig("host=127.0.0.1 sslmode=disable database=shop user=" + user)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return New(f), nil }
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestQueriesReachTheBackendWithDatabaseAndUser(t *testing.T) {
	f := &fake{}
	db := open(t, f, "demo")
	for range 3 {
		var who string
		if err := db.QueryRowContext(t.Context(), "SELECT 1").Scan(&who); err != nil || who != "shop/demo" {
			t.Fatalf("got %q, %v", who, err)
		}
	}
	if f.queries < 3 {
		t.Fatalf("backend ran %d queries", f.queries)
	}
}

func TestRefusedStartKeepsItsSQLSTATE(t *testing.T) {
	err := open(t, &fake{}, "nobody").PingContext(t.Context())
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "28000" {
		t.Fatalf("got %v", err)
	}
}

func TestMessagesSplitAcrossWrites(t *testing.T) {
	f := &fake{}
	c := New(f)
	start := binary.BigEndian.AppendUint32(nil, protocol3)
	start = append(start, "user\x00demo\x00database\x00shop\x00\x00"...)
	packet := append(binary.BigEndian.AppendUint32(nil, uint32(len(start)+4)), start...) //nolint:gosec // test strings
	packet = append(packet, msg('Q', "SELECT 1\x00")...)
	for _, b := range packet {
		if _, err := c.Write([]byte{b}); err != nil {
			t.Fatal(err)
		}
	}
	if f.queries != 1 {
		t.Fatalf("backend ran %d queries", f.queries)
	}
}
