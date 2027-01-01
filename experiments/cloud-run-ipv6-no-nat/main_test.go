// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"net/netip"
	"testing"
)

func TestParseEcho(t *testing.T) {
	tests := []struct {
		name, body, want string
		wantErr          bool
	}{
		{"bare IPv4", "203.0.113.7", "203.0.113.7", false},
		{"bare IPv6", "2001:db8::7\n", "2001:db8::7", false},
		{"Cloudflare trace", "fl=1\nh=www.cloudflare.com\nip=2001:db8::7\nts=1\n", "2001:db8::7", false},
		{"not an address", "<html></html>", "", true},
		{"empty", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseEcho(tt.body)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}
			if err == nil && got.String() != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestTLSStatus(t *testing.T) {
	tests := []struct {
		name string
		ok   map[string]bool
		want status
	}{
		{"all", map[string]bool{"www.cloudflare.com": true, "www.wikipedia.org": true, "www.debian.org": true}, pass},
		{"Cloudflare and one other", map[string]bool{"www.cloudflare.com": true, "www.debian.org": true}, pass},
		{"Cloudflare only", map[string]bool{"www.cloudflare.com": true}, fail},
		{"others only", map[string]bool{"www.wikipedia.org": true, "www.debian.org": true}, fail},
		{"none", nil, fail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tlsStatus(tt.ok); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSourceStatus(t *testing.T) {
	want := netip.MustParsePrefix("2001:db8:1:2::/64")
	in := netip.MustParseAddr("2001:db8:1:2::5")
	out := netip.MustParseAddr("2001:db8:1:3::5")
	tests := []struct {
		name string
		seen []netip.Addr
		in   netip.Prefix
		want status
	}{
		{"inside", []netip.Addr{in, in}, want, pass},
		{"one outside", []netip.Addr{in, out}, want, fail},
		{"nothing observed", nil, want, unknown},
		{"no subnet", []netip.Addr{in}, netip.Prefix{}, unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sourceStatus(tt.seen, tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
