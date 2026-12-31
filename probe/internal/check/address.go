// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"net/netip"
	"slices"
)

// globalUnicast is the only IPv6 range in public use. Everything outside it is
// refused, which covers loopback, link-local, unique local and multicast
// addresses, and the IPv4-mapped and NAT64 forms that embed an IPv4 address.
var globalUnicast = netip.MustParsePrefix("2000::/3")

// blockedPrefixes follows the IANA special-purpose address registries.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // shared address space; Alibaba Cloud metadata
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("168.63.129.16/32"), // Azure platform services
	netip.MustParsePrefix("169.254.0.0/16"),   // link-local; most cloud metadata
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), // protocol assignments; Oracle Cloud metadata
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), // former 6to4 relays
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),

	netip.MustParsePrefix("2001::/23"), // protocol assignments, including Teredo
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4, which embeds an IPv4 address
	netip.MustParsePrefix("3fff::/20"),
}

// isPublic reports whether the probe may connect to addr.
func isPublic(addr netip.Addr) bool {
	if !addr.Is4() && !globalUnicast.Contains(addr) {
		return false
	}
	return !slices.ContainsFunc(blockedPrefixes, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// selectAddresses returns at most limit addresses in a stable order. It
// alternates between IPv4 and IPv6, so that neither can crowd out the other.
func selectAddresses(ipv4, ipv6 []netip.Addr, limit int) []netip.Addr {
	var selected []netip.Addr
	for i := range max(len(ipv4), len(ipv6)) {
		if i < len(ipv4) {
			selected = append(selected, ipv4[i])
		}
		if i < len(ipv6) {
			selected = append(selected, ipv6[i])
		}
	}
	selected = selected[:min(len(selected), limit)]
	slices.SortFunc(selected, netip.Addr.Compare)
	return selected
}
