// SPDX-License-Identifier: GPL-3.0-or-later

package dbx

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// Pool keeps one *sql.DB per session and closes it once idle; losing it on restart costs one reconnect.
type Pool struct {
	idle time.Duration
	now  func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	opening map[string]*sync.Mutex
	stop    chan struct{}
	once    sync.Once
}

type entry struct {
	db   *sql.DB
	used time.Time
}

// NewPool returns a pool that closes databases unused for idle.
func NewPool(idle time.Duration) *Pool {
	return &Pool{idle: idle, now: time.Now, entries: map[string]*entry{}, opening: map[string]*sync.Mutex{}, stop: make(chan struct{})}
}

// Key identifies a session's connection settings without keeping the password readable.
func Key(server, user, password string) string {
	h := sha256.New()
	for _, s := range []string{server, user, password} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Get returns the cached database for key, opening it with open when missing.
func (p *Pool) Get(ctx context.Context, key string, open func(context.Context) (*sql.DB, error)) (*sql.DB, error) {
	p.mu.Lock()
	if e, ok := p.entries[key]; ok {
		e.used = p.now()
		p.mu.Unlock()
		return e.db, nil
	}
	// one open per key at a time, so parallel requests do not each dial
	m, ok := p.opening[key]
	if !ok {
		m = &sync.Mutex{}
		p.opening[key] = m
	}
	p.mu.Unlock()

	m.Lock()
	defer m.Unlock()
	p.mu.Lock()
	if e, ok := p.entries[key]; ok {
		e.used = p.now()
		p.mu.Unlock()
		return e.db, nil
	}
	p.mu.Unlock()

	db, err := open(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.opening, key)
	if err != nil {
		return nil, err
	}
	p.entries[key] = &entry{db: db, used: p.now()}
	return db, nil
}

// DatabaseKey is the pool key of one PostgreSQL database of a session, which Drop of the session takes too.
func DatabaseKey(key, database string) string {
	return key + "/" + database
}

// Drop closes and forgets the pool for key, with the per-database pools of the same session.
func (p *Pool) Drop(key string) {
	p.mu.Lock()
	var gone []*sql.DB
	for k, e := range p.entries {
		if k == key || strings.HasPrefix(k, key+"/") {
			gone = append(gone, e.db)
			delete(p.entries, k)
		}
	}
	p.mu.Unlock()
	for _, db := range gone {
		_ = db.Close()
	}
}

// Len reports how many databases are open.
func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries)
}

func (p *Pool) sweep() {
	var stale []*sql.DB
	p.mu.Lock()
	for k, e := range p.entries {
		if p.now().Sub(e.used) >= p.idle {
			stale = append(stale, e.db)
			delete(p.entries, k)
		}
	}
	p.mu.Unlock()
	for _, db := range stale {
		_ = db.Close()
	}
}

// Run sweeps idle databases until Close.
func (p *Pool) Run() {
	t := time.NewTicker(p.idle / 4)
	defer t.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-t.C:
			p.sweep()
		}
	}
}

// Close stops the sweeper and closes every database.
func (p *Pool) Close() {
	p.once.Do(func() { close(p.stop) })
	p.mu.Lock()
	all := p.entries
	p.entries = map[string]*entry{}
	p.mu.Unlock()
	for _, e := range all {
		_ = e.db.Close()
	}
}
