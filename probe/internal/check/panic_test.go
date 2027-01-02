// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// An unrecovered panic in a goroutine would end this test process, as it would
// end the probe with every other check in it.
func TestCheckSurvivesPanic(t *testing.T) {
	ca := newTestCA(t)
	network := testNetwork{"8.0.0.2": serveTLS(t, &tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))},
	})}

	t.Run("while connecting", func(t *testing.T) {
		dial := func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			if addr.Addr().String() != "8.0.0.2" {
				panic("test")
			}
			return network.dial(ctx, addr)
		}
		result := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1", "8.0.0.2", "2600::1"), dial: dial})
		for i, want := range []string{"not_tested probe_error", "ok", "not_tested ipv6_unavailable"} {
			if got := outcome(result.Endpoints[i]); got != want {
				t.Errorf("endpoint %v = %q, want %q", result.Endpoints[i].IP, got, want)
			}
		}
	})

	t.Run("while resolving", func(t *testing.T) {
		lookup := func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
			if qtype == dnsmessage.TypeAAAA {
				panic("test")
			}
			return staticDNS("8.0.0.2")(ctx, host, qtype)
		}
		result := mustCheck(t, &Checker{roots: ca.roots, lookup: lookup, dial: network.dial})
		if result.DNS.Status != DNSPartial || outcome(result.Endpoints[0]) != "ok" {
			t.Errorf("DNS status, endpoint = %q, %q, want partial, ok", result.DNS.Status, outcome(result.Endpoints[0]))
		}
	})

	t.Run("while reading a certificate", func(t *testing.T) {
		ip := netip.MustParseAddr("8.0.0.1")
		// A certificate without a serial number, which crypto/x509 never
		// returns, stands in for one that breaks an assumption of ours.
		broken := attempt{status: StatusOK, reached: true, session: &session{chain: []*x509.Certificate{{}}}}
		d := new(Checker).describe(testHost, ip, broken, time.Now())
		got, chain := d.endpoint, d.chain
		if outcome(got) != "not_tested probe_error" || got.IP != ip || got.LeafSHA256 != "" || chain != nil || d.leaf != nil {
			t.Errorf("describe = %+v, %v, want not_tested probe_error without a certificate", got, chain)
		}
		// The address did answer, which proves that the probe's IPv6 works.
		if !d.reached {
			t.Error("describe lost that the address was reached")
		}
	})

	// Without its findings, a result would claim that nothing is wrong.
	t.Run("while evaluating the findings", func(t *testing.T) {
		// Ok without a certificate, which tryAddress never returns.
		broken := []described{withoutCertificate(netip.MustParseAddr("8.0.0.1"), StatusOK, "")}
		if got, err := new(Checker).newResult(Request{}, testHost, time.Now(), time.Now(), DNS{Status: DNSOK}, broken); err == nil {
			t.Errorf("newResult = %+v, want an error", got)
		}
	})
}
