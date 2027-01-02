// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"net/netip"
	"sync"
	"time"
)

// timeoutRetries is how often an address that timed out is tried again.
const timeoutRetries = 1

// busyRetries is how often an address that waited for the probe is tried again.
const busyRetries = 2

// ipv6References are public resolvers that accept TCP connections on port 443.
// One of them must answer before an unreachable IPv6 address counts as a fault
// of the site.
var ipv6References = []netip.AddrPort{
	netip.MustParseAddrPort("[2001:4860:4860::8888]:443"), // Google
	netip.MustParseAddrPort("[2606:4700:4700::1111]:443"), // Cloudflare
}

// tryAll checks every address and returns the outcomes in the same order. One
// address failing does not affect the others. Each certificate is described as
// soon as it is read, because keeping the chains of many checks until their end
// would take more memory than an instance has.
func (c *Checker) tryAll(ctx context.Context, host string, addrs []netip.AddrPort, now time.Time) []described {
	results := make([]described, len(addrs))
	var allowed []int
	var hasIPv6 bool
	for i, addr := range addrs {
		if !isPublic(addr.Addr()) {
			results[i] = withoutCertificate(addr.Addr(), StatusBlocked, "address_not_public")
			continue
		}
		allowed = append(allowed, i)
		hasIPv6 = hasIPv6 || addr.Addr().Is6()
	}

	ipv6Ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var ipv6Up <-chan bool
	if hasIPv6 {
		ipv6Up = testIPv6(ipv6Ctx, c.dial)
	}

	share := make(chan struct{}, maxLargeForOneCheck)
	try := func(i int) described {
		m := meter{share: share}
		defer m.release()
		a := orOnPanic(attempt{status: StatusNotTested, reason: "probe_error"}, func() attempt {
			return tryAddress(ctx, c.dial, host, addrs[i], &m)
		}, "host", host, "address", addrs[i])
		return c.describe(host, addrs[i].Addr(), a, now)
	}
	tryEach(allowed, func(i int) { results[i] = try(i) })

	if hasIPv6 {
		markUntestableIPv6(results, addrs, ipv6Up)
	}

	retry := func(again func(described) bool) {
		var indexes []int
		for _, i := range allowed {
			if again(results[i]) {
				indexes = append(indexes, i)
			}
		}
		tryEach(indexes, func(i int) { results[i] = better(results[i], try(i)) })
	}
	// Retry only after every address had its first attempt, so that a retry
	// never takes time from an address that was not tried yet. An address that
	// waited for the probe had no full attempt, so it goes first.
	for range busyRetries {
		retry(func(d described) bool { return d.busy })
	}
	for range timeoutRetries {
		retry(func(d described) bool { return d.endpoint.Status == StatusTimeout })
	}
	return results
}

// better chooses between two attempts. If only one read a certificate, it says
// more. Otherwise the retry counts, unless it did not finish.
func better(first, retry described) described {
	if hadCert, hasCert := first.leaf != nil, retry.leaf != nil; hadCert != hasCert {
		if hasCert {
			return retry
		}
		return first
	}
	if retry.endpoint.Status == StatusNotTested {
		return first
	}
	return retry
}

// tryEach calls try for each index, at most maxParallel at a time.
func tryEach(indexes []int, try func(i int)) {
	slots := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for _, i := range indexes {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			try(i)
		})
	}
	wg.Wait()
}

// markUntestableIPv6 changes failed IPv6 addresses to not tested if the probe
// has no working IPv6 connection of its own.
func markUntestableIPv6(results []described, addrs []netip.AddrPort, ipv6Up <-chan bool) {
	var unreached []int
	for i, addr := range addrs {
		if !addr.Addr().Is6() || results[i].endpoint.Status == StatusBlocked {
			continue
		}
		if results[i].reached {
			return // one answer proves that IPv6 works
		}
		unreached = append(unreached, i)
	}
	if len(unreached) == 0 || <-ipv6Up {
		return
	}
	for _, i := range unreached {
		results[i] = withoutCertificate(addrs[i].Addr(), StatusNotTested, "ipv6_unavailable")
	}
}

// testIPv6 reports whether any reference address accepts a connection. The
// channel is buffered, so the result may be ignored.
func testIPv6(ctx context.Context, dial dialFunc) <-chan bool {
	up := make(chan bool, 1)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, connectLimit)
		defer cancel()
		answered := make(chan bool, len(ipv6References))
		for _, addr := range ipv6References {
			go func() {
				answered <- orOnPanic(false, func() bool {
					conn, err := dial(ctx, addr)
					if err != nil {
						return false
					}
					conn.Close()
					return true
				}, "address", addr)
			}()
		}
		for range ipv6References {
			if <-answered {
				up <- true
				return
			}
		}
		up <- false
	}()
	return up
}
