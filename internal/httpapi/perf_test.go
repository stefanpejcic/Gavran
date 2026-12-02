// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"runtime"
	"sort"
	"sync/atomic"
	"testing"
	"time"
)

// The perf budgets run against one server named in GAVRAN_PERF_SERVER, with a 10M-row, roughly 1 GB table
// that the test builds once and keeps, since building it takes minutes.
const perfRows = 10_000_000

func perfSetup(t *testing.T) *client {
	addr := os.Getenv("GAVRAN_PERF_SERVER")
	if addr == "" {
		t.Skip("GAVRAN_PERF_SERVER not set")
	}
	t.Setenv("GAVRAN_IT_SERVERS", addr)
	h, names := itServer(t)
	cookie, s := login(t, h, fmt.Sprintf(`{"server":%q,"user":"alice","password":%q}`, names[0], itPassword()))
	c := &client{t: t, h: h, cookie: cookie, csrf: s.CSRF}

	var res queryResult
	c.do("POST", "/api/query", `{"sql":"SELECT COUNT(*) FROM alice_perf.big"}`, &res)
	if len(res.Results) == 1 && res.Results[0].Error == nil && fmt.Sprint(res.Results[0].Rows[0][0]) == fmt.Sprint(perfRows) {
		return c
	}
	start := time.Now()
	steps := []string{
		"DROP DATABASE IF EXISTS alice_perf",
		"CREATE DATABASE alice_perf",
		"CREATE TABLE alice_perf.big (id INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, n INT NOT NULL, label VARCHAR(40) NOT NULL, pad CHAR(60) NOT NULL, created DATETIME NOT NULL) ENGINE=InnoDB",
		"INSERT INTO alice_perf.big (n, label, pad, created) VALUES (1, 'row', REPEAT('x', 60), '2025-01-01 00:00:00')",
	}
	for _, s := range steps {
		if _, err := c.raw(s); err != nil {
			t.Fatal(err)
		}
	}
	// doubling reaches 10M rows in 24 steps; the last step tops up exactly
	for n := 1; n < perfRows; n *= 2 {
		add := n
		if n*2 > perfRows {
			add = perfRows - n
		}
		q := fmt.Sprintf("INSERT INTO alice_perf.big (n, label, pad, created) SELECT n + id, CONCAT('row ', id), pad, created + INTERVAL id SECOND FROM alice_perf.big ORDER BY id LIMIT %d", add)
		if _, err := c.raw(q); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = c.raw("ANALYZE TABLE alice_perf.big")
	t.Logf("built %d rows in %s", perfRows, time.Since(start).Round(time.Second))
	return c
}

func TestPerfFirstPage(t *testing.T) {
	c := perfSetup(t)
	var times []time.Duration
	for i := 0; i < 7; i++ {
		start := time.Now()
		var p page
		if code := c.do("POST", "/api/databases/alice_perf/tables/big/rows/query", `{"limit":50}`, &p); code != 200 || len(p.Rows) != 50 || p.Exact {
			t.Fatalf("page %d %d %v", code, len(p.Rows), p.Exact)
		}
		times = append(times, time.Since(start))
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	median := times[len(times)/2]
	t.Logf("first page median %s, all %v", median, times)
	if median > 300*time.Millisecond {
		t.Errorf("first page took %s, budget 300ms", median)
	}
}

type countWriter struct{ n atomic.Int64 }

func (w *countWriter) Write(p []byte) (int, error) { w.n.Add(int64(len(p))); return len(p), nil }

func TestPerfExportFlatMemory(t *testing.T) {
	c := perfSetup(t)
	r := httptest.NewRequest("GET", `/api/databases/alice_perf/export?format=sql&tables=["big"]`, nil)
	r.AddCookie(c.cookie)
	out := &countWriter{}
	rec := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), body: out}

	var peak atomic.Uint64
	done := make(chan struct{})
	go func() {
		var m runtime.MemStats
		tick := time.Now()
		for {
			if time.Since(tick) > 10*time.Second {
				t.Logf("%d MB so far", out.n.Load()>>20)
				tick = time.Now()
			}
			select {
			case <-done:
				return
			case <-time.After(50 * time.Millisecond):
				runtime.ReadMemStats(&m)
				if m.HeapInuse > peak.Load() {
					peak.Store(m.HeapInuse)
				}
			}
		}
	}()
	start := time.Now()
	c.h.ServeHTTP(rec, r)
	close(done)
	t.Logf("exported %d MB in %s, peak heap %d MB", out.n.Load()>>20, time.Since(start).Round(time.Millisecond), peak.Load()>>20)
	if rec.Code != 200 || out.n.Load() < 900<<20 {
		t.Fatalf("export %d, %d bytes", rec.Code, out.n.Load())
	}
	if peak.Load() > 64<<20 {
		t.Errorf("peak heap %d MB, budget 64 MB", peak.Load()>>20)
	}
}

// streamRecorder discards the body as it comes, so the test measures the server and not a buffer.
type streamRecorder struct {
	*httptest.ResponseRecorder
	body io.Writer
}

func (s *streamRecorder) Write(p []byte) (int, error) {
	if s.Code == 0 {
		s.WriteHeader(200)
	}
	return s.body.Write(p)
}

// WriteString must be caught too: bufio hands large strings straight to it.
func (s *streamRecorder) WriteString(str string) (int, error) { return s.Write([]byte(str)) }
