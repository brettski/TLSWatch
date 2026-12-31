// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// Every address serves the most text it can, in characters that JSON writes as
// six bytes each.
func TestCheckLimitsResultSize(t *testing.T) {
	ca := newTestCA(t)
	key := ecdsaKey(t)
	costly := strings.Repeat("<", 300)

	network := testNetwork{}
	var addrs []string
	for i := range maxAddresses {
		ip := netip.AddrFrom4([4]byte{8, 0, 0, byte(i + 1)}).String()
		addrs = append(addrs, ip)
		// All leaves fit, but only if they are listed before the rest.
		leaf := leafTemplate()
		leaf.DNSNames = append(leaf.DNSNames, slices.Repeat([]string{costly}, 3)...)
		cert := ca.issue(t, leaf, key)
		for j := range 50 {
			extra := leafTemplate()
			extra.Subject.CommonName = fmt.Sprintf("%d-%d", i, j)
			extra.DNSNames = slices.Repeat([]string{costly}, 4)
			cert.Certificate = append(cert.Certificate, ca.issue(t, extra, key).Certificate[0])
		}
		network[ip] = serveTLS(t, &tls.Config{Certificates: []tls.Certificate{cert}})
	}
	lookup := func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
		answer, err := staticDNS(addrs...)(ctx, host, qtype)
		answer.cnames = slices.Repeat([]string{strings.Repeat("<", 253)}, maxCNAMEs)
		return answer, err
	}
	result := mustCheck(t, &Checker{roots: ca.roots, lookup: lookup, dial: network.dial})

	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > maxResultBytes {
		t.Errorf("result has %d bytes, want at most %d", len(encoded), maxResultBytes)
	}
	listed := map[string]bool{}
	for _, e := range result.Endpoints {
		if e.Status != StatusOK || !e.Validation.Trusted {
			t.Errorf("%v = %s, trusted %t, want ok, trusted: the limits must not change the verdict", e.IP, outcome(e), e.Validation.Trusted)
		}
		// 50 extra certificates, the leaf and the intermediate.
		if len(e.ChainSHA256) != 20 || e.ChainOmitted != 32 {
			t.Errorf("%v lists %d certificates and omits %d, want 20 and 32", e.IP, len(e.ChainSHA256), e.ChainOmitted)
		}
		if _, ok := result.Certificates[e.LeafSHA256]; !ok {
			t.Errorf("%v: leaf missing from the certificates", e.IP)
		}
		for _, sum := range e.ChainSHA256 {
			listed[sum] = true
		}
	}
	if missing := len(listed) - len(result.Certificates); missing == 0 || missing != result.CertificatesOmitted {
		t.Errorf("%d certificates missing, certificates_omitted = %d, want the same number above 0", missing, result.CertificatesOmitted)
	}
}

func TestCheckLimitsNames(t *testing.T) {
	ca := newTestCA(t)
	template := leafTemplate()
	template.Subject.CommonName = strings.Repeat("é", 257)
	template.Subject.Organization = []string{strings.Repeat("é", 256)}
	template.DNSNames = []string{strings.Repeat("a", 257)}
	for i := range 149 {
		template.DNSNames = append(template.DNSNames, fmt.Sprintf("host-%d.tlswatch-test.com", i))
	}
	template.DNSNames = append(template.DNSNames, testHost)
	network := testNetwork{"8.0.0.1": serveTLS(t, &tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, template, ecdsaKey(t))},
	})}
	result := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial})

	endpoint := result.Endpoints[0]
	leaf := result.Certificates[endpoint.LeafSHA256]
	if len(leaf.Names) != 100 || leaf.NamesOmitted != 51 {
		t.Errorf("listed %d names and omitted %d, want 100 and 51", len(leaf.Names), leaf.NamesOmitted)
	}
	if want := strings.Repeat("a", 255) + "…"; leaf.Names[0] != want {
		t.Errorf("name of 257 characters = %q, want %q", leaf.Names[0], want)
	}
	if !endpoint.Validation.NameMatch {
		t.Error("name_match = false for a hostname among the omitted names, want true")
	}
	if want := strings.Repeat("é", 255) + "…"; leaf.Subject.CommonName != want {
		t.Errorf("common name of 257 characters = %q, want %q", leaf.Subject.CommonName, want)
	}
	if want := strings.Repeat("é", 256); leaf.Subject.Organization != want {
		t.Errorf("organization of 256 characters = %q, want it unchanged", leaf.Subject.Organization)
	}
}
