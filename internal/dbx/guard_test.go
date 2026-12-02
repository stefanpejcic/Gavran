// SPDX-License-Identifier: GPL-3.0-or-later

package dbx

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestAllowedAddr(t *testing.T) {
	cases := []struct {
		ip           string
		strict, open bool
	}{
		{"203.0.113.10", true, true},
		{"8.8.8.8", true, true},
		{"2001:4860:4860::8888", true, true},
		{"127.0.0.1", false, true},
		{"::1", false, true},
		{"10.1.2.3", false, true},
		{"172.16.0.1", false, true},
		{"192.168.1.1", false, true},
		{"fd12::1", false, true},
		{"100.64.0.1", false, true},
		{"169.254.1.1", false, true},
		{"fe80::1", false, true},
		{"::ffff:10.0.0.1", false, true},
		{"::ffff:127.0.0.1", false, true},
		// metadata services stay blocked even when private addresses are allowed
		{"169.254.169.254", false, false},
		{"fd00:ec2::254", false, false},
		{"0.0.0.0", false, false},
		{"::", false, false},
		{"224.0.0.1", false, false},
		{"255.255.255.255", false, false},
		{"ff02::1", false, false},
	}
	for _, tc := range cases {
		a := netip.MustParseAddr(tc.ip)
		if got := AllowedAddr(a, false); got != tc.strict {
			t.Errorf("%s strict = %v", tc.ip, got)
		}
		if got := AllowedAddr(a, true); got != tc.open {
			t.Errorf("%s with private = %v", tc.ip, got)
		}
	}
}

func TestGuardedDialChecksResolvedAddress(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())

	// the name resolves to loopback, which only passes when private addresses are allowed
	lookup := func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	strict := guardedDial(lookup, false)
	if _, err := strict(context.Background(), "tcp", net.JoinHostPort("db.example.com", port)); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("strict err = %v", err)
	}
	open := guardedDial(lookup, true)
	c, err := open(context.Background(), "tcp", net.JoinHostPort("db.example.com", port))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()

	// one bad address among good ones blocks the name, so a rebinding answer cannot sneak in
	mixed := func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("203.0.113.10"), netip.MustParseAddr("10.0.0.1")}, nil
	}
	if _, err := guardedDial(mixed, false)(context.Background(), "tcp", "db.example.com:3306"); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("mixed err = %v", err)
	}
}
