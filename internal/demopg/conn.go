// SPDX-License-Identifier: GPL-3.0-or-later

// Package demopg is the network of the PostgreSQL demo: a connection whose other end is a PostgreSQL running in the browser.
package demopg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// Backend is the PostgreSQL in the page.
type Backend interface {
	// Start checks that user may open database; a *StartError is sent to the client as the server's own refusal.
	Start(database, user string) error
	// Exec runs protocol messages in that database as that user and returns the server's answer.
	Exec(database, user string, messages []byte) ([]byte, error)
}

// StartError refuses a connection with a SQLSTATE.
type StartError struct{ Code, Message string }

func (e *StartError) Error() string { return e.Message }

const (
	protocol3     = 196608
	cancelRequest = 80877102
	maxStartup    = 10_000
)

var errStartup = errors.New("demopg: unexpected startup packet")

// Conn is the client's side of a connection. Writes run on the backend at once. A read with no answer to give waits
// like a socket does: pgx reads ahead while a write is slow, and would take an end of file for a closed connection.
type Conn struct {
	backend Backend

	writing        sync.Mutex // held for a whole write, which may take as long as its query
	in             bytes.Buffer
	started        bool
	database, user string

	mu       sync.Mutex // guards what reads use, never held while the backend works
	changed  *sync.Cond
	out      bytes.Buffer
	gone     bool
	deadline time.Time
	timer    *time.Timer
}

// New returns a connection that has not sent its startup packet yet.
func New(b Backend) *Conn {
	c := &Conn{backend: b}
	c.changed = sync.NewCond(&c.mu)
	return c
}

func (c *Conn) Write(p []byte) (int, error) {
	c.writing.Lock()
	defer c.writing.Unlock()
	c.mu.Lock()
	gone := c.gone
	c.mu.Unlock()
	if gone {
		return 0, net.ErrClosed
	}
	c.in.Write(p)
	if !c.started {
		if err := c.startup(); err != nil {
			return 0, err
		}
	}
	if !c.started {
		return len(p), nil
	}
	if err := c.forward(); err != nil {
		return 0, err
	}
	return len(p), nil
}

// startup answers the first packet, which has no type byte, once all of it is here.
func (c *Conn) startup() error {
	b := c.in.Bytes()
	if len(b) < 8 {
		return nil
	}
	n := int(binary.BigEndian.Uint32(b))
	if n < 8 || n > maxStartup {
		return errStartup
	}
	if len(b) < n {
		return nil
	}
	code, body := binary.BigEndian.Uint32(b[4:]), string(b[8:n])
	c.in.Next(n)
	if code == cancelRequest {
		// a statement holds the page's only thread, so by the time this runs there is nothing left to cancel
		c.hangUp()
		return nil
	}
	if code>>16 != protocol3>>16 {
		return errStartup
	}
	fields := strings.Split(body, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		switch fields[i] {
		case "user":
			c.user = fields[i+1]
		case "database":
			c.database = fields[i+1]
		}
	}
	if err := c.backend.Start(c.database, c.user); err != nil {
		var se *StartError
		if !errors.As(err, &se) {
			return err
		}
		c.message('E', "SFATAL\x00VFATAL\x00C"+se.Code+"\x00M"+se.Message+"\x00\x00")
		c.hangUp()
		return nil
	}
	c.started = true
	c.message('R', "\x00\x00\x00\x00")
	for _, kv := range [][2]string{{"client_encoding", "UTF8"}, {"standard_conforming_strings", "on"}, {"integer_datetimes", "on"}} {
		c.message('S', kv[0]+"\x00"+kv[1]+"\x00")
	}
	c.message('K', "\x00\x00\x00\x01\x00\x00\x00\x01")
	c.message('Z', "I")
	return nil
}

// forward hands complete messages up to a query or a sync to the backend; the server answers only then.
func (c *Conn) forward() error {
	for {
		b, at := c.in.Bytes(), 0
		ready := false
		for !ready {
			if len(b)-at < 5 {
				return nil
			}
			n := int(binary.BigEndian.Uint32(b[at+1:])) + 1
			if n < 5 || len(b)-at < n {
				return nil
			}
			switch b[at] {
			case 'X':
				c.hangUp()
				return nil
			case 'Q', 'S', 'F', 'H':
				ready = true
			}
			at += n
		}
		answer, err := c.backend.Exec(c.database, c.user, bytes.Clone(b[:at]))
		c.in.Next(at)
		if err != nil {
			c.hangUp()
			return err
		}
		c.answer(answer)
	}
}

func (c *Conn) message(kind byte, body string) {
	b := binary.BigEndian.AppendUint32([]byte{kind}, uint32(len(body)+4)) //nolint:gosec // a few short strings
	c.answer(append(b, body...))
}

func (c *Conn) answer(b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.out.Write(b)
	c.changed.Broadcast()
}

// hangUp ends the connection; what was already answered can still be read.
func (c *Conn) hangUp() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gone = true
	c.changed.Broadcast()
}

func (c *Conn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		switch {
		case !c.deadline.IsZero() && !time.Now().Before(c.deadline):
			return 0, os.ErrDeadlineExceeded
		case c.out.Len() > 0:
			return c.out.Read(p)
		case c.gone:
			return 0, io.EOF
		}
		c.changed.Wait()
	}
}

// Close ends the connection; the backend goes on for the others.
func (c *Conn) Close() error {
	c.hangUp()
	return nil
}

type addr struct{}

func (addr) Network() string { return "browser" }
func (addr) String() string  { return "browser" }

// LocalAddr and the rest of net.Conn have nothing to say here.
func (c *Conn) LocalAddr() net.Addr { return addr{} }

// RemoteAddr is this page too.
func (c *Conn) RemoteAddr() net.Addr { return addr{} }

// SetDeadline is for reads only: a write has run by the time it returns.
func (c *Conn) SetDeadline(t time.Time) error { return c.SetReadDeadline(t) }

// SetReadDeadline wakes a waiting read when t comes.
func (c *Conn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.deadline = t
	if !t.IsZero() {
		c.timer = time.AfterFunc(time.Until(t), func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.changed.Broadcast()
		})
	}
	c.changed.Broadcast()
	return nil
}

// SetWriteDeadline does nothing.
func (c *Conn) SetWriteDeadline(time.Time) error { return nil }
