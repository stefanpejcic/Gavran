// SPDX-License-Identifier: GPL-3.0-or-later

package dbx

import (
	"context"
	"net"
	"net/netip"
	"runtime"
	"testing"
)

func TestSourceDial(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("every 127/8 address is local only on Linux")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	seen := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			seen <- err.Error()
			return
		}
		seen <- c.RemoteAddr().(*net.TCPAddr).IP.String()
		c.Close()
	}()
	dial := sourceDial(netip.MustParseAddr("127.0.0.2"))
	c, err := dial(context.Background(), "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if got := <-seen; got != "127.0.0.2" {
		t.Errorf("the server saw %s", got)
	}
}
