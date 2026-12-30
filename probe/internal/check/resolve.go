// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"net/netip"
	"slices"
	"sync"

	"golang.org/x/net/dns/dnsmessage"
)

// DNSStatus is the outcome of resolving the host.
type DNSStatus string

const (
	DNSOK           DNSStatus = "ok"
	DNSPartial      DNSStatus = "partial"
	DNSNameNotFound DNSStatus = "name_not_found"
	DNSNoAddresses  DNSStatus = "no_addresses"
	DNSLookupFailed DNSStatus = "lookup_failed"
)

// DNS describes how the host was resolved.
type DNS struct {
	Status           DNSStatus `json:"status"`
	FailedLookups    []string  `json:"failed_lookups"`
	CNAMEs           []string  `json:"cnames"`
	AddressesFound   int       `json:"addresses_found"`
	AddressesSkipped int       `json:"addresses_skipped"`
}

// lookupFunc returns the records of one type for host. It returns an error only
// if no resolver gave a usable answer.
type lookupFunc func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error)

// resolve looks up the A and AAAA records of host and selects the addresses to
// check.
func resolve(ctx context.Context, lookup lookupFunc, host string) (DNS, []netip.Addr) {
	ctx, cancel := context.WithTimeout(ctx, dnsLimit)
	defer cancel()

	var a, aaaa dnsAnswer
	var aErr, aaaaErr error
	var wg sync.WaitGroup
	wg.Go(func() { a, aErr = lookup(ctx, host, dnsmessage.TypeA) })
	wg.Go(func() { aaaa, aaaaErr = lookup(ctx, host, dnsmessage.TypeAAAA) })
	wg.Wait()

	// Empty lists, not nil, so that the JSON holds [] and not null.
	result := DNS{FailedLookups: []string{}, CNAMEs: []string{}}
	if aErr != nil {
		result.FailedLookups = append(result.FailedLookups, "A")
	}
	if aaaaErr != nil {
		result.FailedLookups = append(result.FailedLookups, "AAAA")
	}
	// Both answers normally hold the same path.
	result.CNAMEs = append(result.CNAMEs, a.cnames...)
	if len(a.cnames) == 0 {
		result.CNAMEs = append(result.CNAMEs, aaaa.cnames...)
	}

	ipv4, ipv6 := sortedUnique(a.addrs), sortedUnique(aaaa.addrs)
	selected := selectAddresses(ipv4, ipv6, maxAddresses)
	result.AddressesFound = len(ipv4) + len(ipv6)
	result.AddressesSkipped = result.AddressesFound - len(selected)

	failed := len(result.FailedLookups) > 0
	switch {
	case result.AddressesFound > 0 && failed:
		result.Status = DNSPartial
	case result.AddressesFound > 0:
		result.Status = DNSOK
	case failed:
		result.Status = DNSLookupFailed
	case a.nameExists || aaaa.nameExists:
		result.Status = DNSNoAddresses
	default:
		result.Status = DNSNameNotFound
	}
	return result, selected
}

func sortedUnique(addrs []netip.Addr) []netip.Addr {
	return slices.Compact(slices.SortedFunc(slices.Values(addrs), netip.Addr.Compare))
}
