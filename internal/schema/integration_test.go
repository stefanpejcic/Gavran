// SPDX-License-Identifier: GPL-3.0-or-later

package schema

import (
	"context"
	"database/sql"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stefanpejcic/gavran/internal/config"
	"github.com/stefanpejcic/gavran/internal/dbx"
	"github.com/stefanpejcic/gavran/internal/dialect"
)

// itDBs connects as alice to every server in GAVRAN_IT_SERVERS; without it the tests skip.
func itDBs(t *testing.T) map[string]*sql.DB {
	t.Helper()
	v := os.Getenv("GAVRAN_IT_SERVERS")
	if v == "" {
		t.Skip("GAVRAN_IT_SERVERS not set")
	}
	pw := os.Getenv("E2E_PASSWORD")
	if pw == "" {
		pw = "user-e2e-only"
	}
	out := map[string]*sql.DB{}
	for _, a := range strings.Split(v, ",") {
		h, p, _ := net.SplitHostPort(strings.TrimSpace(a))
		port, _ := strconv.Atoi(p)
		db, err := (&dbx.Connector{TLS: config.TLSNone}).Open(context.Background(), dbx.Target{Host: h, Port: port}, "alice", pw)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		out[a] = db
	}
	return out
}

func TestIntegrationSchema(t *testing.T) {
	for addr, db := range itDBs(t) {
		t.Run(addr, func(t *testing.T) {
			ctx := context.Background()
			srv, err := DetectServer(ctx, db)
			if err != nil || srv.Major == 0 {
				t.Fatalf("server %+v %v", srv, err)
			}
			dbs, err := Databases(ctx, db, srv)
			if err != nil {
				t.Fatal(err)
			}
			byName := map[string]Database{}
			for _, d := range dbs {
				byName[d.Name] = d
			}
			if byName["shop"].Tables != 6 || byName["shop"].Size == 0 {
				t.Errorf("shop = %+v", byName["shop"])
			}
			if _, ok := byName["sso_axb"]; ok {
				t.Error("alice must not see sso_axb")
			}

			tables, err := Tables(ctx, db, srv, "shop")
			if err != nil {
				t.Fatal(err)
			}
			var view, orders *Table
			for i := range tables {
				switch tables[i].Name {
				case "order_totals":
					view = &tables[i]
				case "orders":
					orders = &tables[i]
				}
			}
			if view == nil || !view.View || view.Rows != nil {
				t.Errorf("view = %+v", view)
			}
			if orders == nil || orders.View || orders.Engine != "InnoDB" || orders.Rows == nil {
				t.Errorf("orders = %+v", orders)
			}

			edge, err := Tables(ctx, db, srv, "edge_cases")
			if err != nil {
				t.Fatal(err)
			}
			names := map[string]bool{}
			for _, tb := range edge {
				names[tb.Name] = true
			}
			for _, want := range []string{"back`tick table", "ćirilica_ћирилица", "select", "<script>alert('table')</script>"} {
				if !names[want] {
					t.Errorf("missing table %q", want)
				}
			}

			cols, err := Columns(ctx, db, "shop", "customers")
			if err != nil || len(cols) != 5 || cols[4].Name != "created_at" || cols[4].Generated || cols[4].Default == nil {
				t.Errorf("customers.created_at %+v %v", cols, err)
			}
			cols, _ = Columns(ctx, db, "edge_cases", "generated_cols")
			if !cols[3].Generated || !strings.Contains(cols[3].Expression, "price") || !cols[4].Generated || cols[1].Generated || cols[1].Expression != "" {
				t.Errorf("generated %+v", cols)
			}

			colls, err := Collations(ctx, db)
			if err != nil || len(colls) < 50 {
				t.Fatalf("collations %d %v", len(colls), err)
			}
			def, err := ServerCollation(ctx, db)
			if err != nil || def == "" {
				t.Errorf("server collation %q %v", def, err)
			}

			create, _ := CreateDatabaseSQL("alice_tmp`x", "utf8mb4_general_ci")
			_, _ = db.ExecContext(ctx, "DROP DATABASE IF EXISTS "+dialect.QuoteIdent("alice_tmp`x"))
			if _, err := db.ExecContext(ctx, create); err != nil {
				t.Fatalf("%s: %v", create, err)
			}
			drop, _ := DropDatabaseSQL("alice_tmp`x")
			if _, err := db.ExecContext(ctx, drop); err != nil {
				t.Fatalf("%s: %v", drop, err)
			}
		})
	}
}
