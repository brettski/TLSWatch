// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"net/netip"
	"testing"
)

func TestIsPublic(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"8.8.8.8", true},
		{"172.15.255.255", true}, // just below 172.16.0.0/12
		{"172.32.0.0", true},     // just above it
		{"100.63.255.255", true},
		{"2600::1", true},
		{"2001:4860:4860::8888", true}, // just outside 2001::/23

		// The far end of each range. The near end or a known host is below.
		{"0.255.255.255", false},
		{"10.255.255.255", false},
		{"100.127.255.255", false},
		{"127.255.255.255", false},
		{"169.254.0.0", false},
		{"169.254.255.255", false},
		{"192.0.0.0", false},
		{"192.0.0.255", false},
		{"192.0.2.255", false},
		{"192.88.99.255", false},
		{"192.168.255.255", false},
		{"198.51.100.255", false},
		{"203.0.113.255", false},
		{"239.255.255.255", false},
		{"2001:1ff:ffff::", false},
		{"2001:db8:ffff::", false},
		{"2002:ffff::", false},
		{"3fff:fff:ffff::", false},

		{"0.0.0.0", false},
		{"10.1.2.3", false},
		{"100.100.100.200", false}, // Alibaba Cloud metadata
		{"127.0.0.1", false},
		{"168.63.129.16", false},   // Azure platform services
		{"169.254.169.254", false}, // cloud metadata
		{"172.16.0.1", false},
		{"172.31.255.255", false},
		{"192.0.0.192", false}, // Oracle Cloud metadata
		{"192.0.2.1", false},
		{"192.88.99.1", false},
		{"192.168.1.1", false},
		{"198.18.0.1", false},
		{"198.19.255.255", false},
		{"198.51.100.1", false},
		{"203.0.113.1", false},
		{"224.0.0.1", false},
		{"240.0.0.1", false},
		{"255.255.255.255", false},

		{"::", false},
		{"::1", false},
		{"::ffff:127.0.0.1", false},   // IPv4-mapped
		{"::ffff:8.8.8.8", false},     // refused even if the IPv4 address is public
		{"::7f00:1", false},           // IPv4-compatible
		{"64:ff9b::a9fe:a9fe", false}, // NAT64 of 169.254.169.254
		{"64:ff9b:1::a00:1", false},   // local-use NAT64
		{"100::1", false},             // discard-only
		{"2001::a9fe:a9fe", false},    // Teredo
		{"2001:db8::1", false},        // documentation
		{"2002:a9fe:a9fe::1", false},  // 6to4 of 169.254.169.254
		{"3fff::1", false},            // documentation
		{"5f00::1", false},            // segment routing
		{"fd00:ec2::254", false},      // AWS metadata
		{"fd20:ce::254", false},       // Google Cloud metadata
		{"fe80::1", false},            // link-local
		{"fec0::1", false},            // former site-local
		{"ff02::1", false},            // multicast
	}
	for _, tt := range tests {
		if got := isPublic(netip.MustParseAddr(tt.addr)); got != tt.want {
			t.Errorf("isPublic(%s) = %t, want %t", tt.addr, got, tt.want)
		}
	}
}
