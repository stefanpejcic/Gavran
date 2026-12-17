// SPDX-License-Identifier: GPL-3.0-or-later

// Package demopg is the network of the PostgreSQL demo: a connection whose other end is a PostgreSQL running in the browser.
package demopg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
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

// Conn is the client's side of a connection. Writes run on the backend at once, so reads never wait for long.
type Conn struct {
	backend        Backend
	mu             sync.Mutex
	in, out        bytes.Buffer
	started, gone  bool
	database, user string
}

// New returns a connection that has not sent its startup packet yet.
func New(b Backend) *Conn { return &Conn{backend: b} }

func (c *Conn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone {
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
		c.gone = true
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
				c.gone = true
				return nil
			case 'Q', 'S', 'F', 'H':
				ready = true
			}
			at += n
		}
		answer, err := c.backend.Exec(c.database, c.user, bytes.Clone(b[:at]))
		c.in.Next(at)
		if err != nil {
			c.gone = true
			return err
		}
		c.out.Write(answer)
	}
}

func (c *Conn) message(kind byte, body string) {
	c.out.WriteByte(kind)
	_ = binary.Write(&c.out, binary.BigEndian, uint32(len(body)+4)) //nolint:gosec // a few short strings
	c.out.WriteString(body)
}

func (c *Conn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.out.Len() == 0 {
		return 0, io.EOF
	}
	return c.out.Read(p)
}

// Close ends the connection; the backend goes on for the others.
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gone = true
	return nil
}

type addr struct{}

func (addr) Network() string { return "browser" }
func (addr) String() string  { return "browser" }

// LocalAddr and the rest of net.Conn have nothing to say here.
func (c *Conn) LocalAddr() net.Addr { return addr{} }

// RemoteAddr is this page too.
func (c *Conn) RemoteAddr() net.Addr { return addr{} }

// SetDeadline does nothing: a write has run by the time it returns.
func (c *Conn) SetDeadline(time.Time) error { return nil }

// SetReadDeadline does nothing.
func (c *Conn) SetReadDeadline(time.Time) error { return nil }

// SetWriteDeadline does nothing.
func (c *Conn) SetWriteDeadline(time.Time) error { return nil }
