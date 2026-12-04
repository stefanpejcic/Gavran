// SPDX-License-Identifier: GPL-3.0-or-later

package dbx

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type nopConnector struct{ closed *atomic.Int32 }

func (n nopConnector) Connect(context.Context) (driver.Conn, error) { return nil, errors.New("unused") }
func (n nopConnector) Driver() driver.Driver                        { return nil }
func (n nopConnector) Close() error                                 { n.closed.Add(1); return nil }

func TestPoolReusesAndEvicts(t *testing.T) {
	var opened, closed atomic.Int32
	now := time.Unix(1000, 0)
	p := NewPool(time.Minute)
	p.now = func() time.Time { return now }
	open := func(context.Context) (*sql.DB, error) {
		opened.Add(1)
		return sql.OpenDB(nopConnector{&closed}), nil
	}

	a, err := p.Get(context.Background(), "k1", open)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := p.Get(context.Background(), "k1", open)
	if a != b || opened.Load() != 1 {
		t.Fatalf("not reused: opened %d", opened.Load())
	}
	_, _ = p.Get(context.Background(), "k2", open)

	now = now.Add(30 * time.Second)
	_, _ = p.Get(context.Background(), "k2", open)
	now = now.Add(45 * time.Second)
	p.sweep()
	if p.Len() != 1 || closed.Load() != 1 {
		t.Fatalf("after sweep len %d closed %d", p.Len(), closed.Load())
	}

	p.Drop("k2")
	if p.Len() != 0 || closed.Load() != 2 {
		t.Fatalf("after drop len %d closed %d", p.Len(), closed.Load())
	}
}

func TestPoolOpenError(t *testing.T) {
	p := NewPool(time.Minute)
	want := errors.New("nope")
	if _, err := p.Get(context.Background(), "k", func(context.Context) (*sql.DB, error) { return nil, want }); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
	if p.Len() != 0 {
		t.Fatal("failed open must not be cached")
	}
}

func TestKeyHidesPassword(t *testing.T) {
	k := Key("Main", "alice", "secret")
	if k == Key("Main", "alice", "other") || k == Key("Main", "bob", "secret") || len(k) != 64 {
		t.Errorf("key %q", k)
	}
}

func TestDropTakesTheDatabasePools(t *testing.T) {
	p := NewPool(time.Minute)
	defer p.Close()
	var closed atomic.Int32
	open := func(context.Context) (*sql.DB, error) { return sql.OpenDB(nopConnector{&closed}), nil }
	key := Key("s", "u", "p")
	for _, k := range []string{key, DatabaseKey(key, "shop"), DatabaseKey(key, "edge_cases"), Key("other", "u", "p")} {
		if _, err := p.Get(context.Background(), k, open); err != nil {
			t.Fatal(err)
		}
	}
	p.Drop(key)
	if p.Len() != 1 || closed.Load() != 3 {
		t.Errorf("left %d pools and closed %d, want only the other session's left", p.Len(), closed.Load())
	}
}
