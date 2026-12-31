// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"errors"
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

	type outcome struct {
		answer dnsAnswer
		err    error
	}
	try := func(qtype dnsmessage.Type) outcome {
		return orOnPanic(outcome{err: errors.New("panic during lookup")}, func() outcome {
			answer, err := lookup(ctx, host, qtype)
			return outcome{answer, err}
		}, "host", host, "type", qtype)
	}
	var a, aaaa outcome
	var wg sync.WaitGroup
	wg.Go(func() { a = try(dnsmessage.TypeA) })
	wg.Go(func() { aaaa = try(dnsmessage.TypeAAAA) })
	wg.Wait()

	// Empty lists, not nil, so that the JSON holds [] and not null.
	result := DNS{FailedLookups: []string{}, CNAMEs: []string{}}
	if a.err != nil {
		result.FailedLookups = append(result.FailedLookups, "A")
	}
	if aaaa.err != nil {
		result.FailedLookups = append(result.FailedLookups, "AAAA")
	}
	// Both answers normally hold the same path.
	result.CNAMEs = append(result.CNAMEs, a.answer.cnames...)
	if len(a.answer.cnames) == 0 {
		result.CNAMEs = append(result.CNAMEs, aaaa.answer.cnames...)
	}

	ipv4, ipv6 := sortedUnique(a.answer.addrs), sortedUnique(aaaa.answer.addrs)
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
	case a.answer.nameExists || aaaa.answer.nameExists:
		result.Status = DNSNoAddresses
	default:
		result.Status = DNSNameNotFound
	}
	return result, selected
}

func sortedUnique(addrs []netip.Addr) []netip.Addr {
	return slices.Compact(slices.SortedFunc(slices.Values(addrs), netip.Addr.Compare))
}
