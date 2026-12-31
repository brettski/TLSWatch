// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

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
			cert.Certificate = slices.Insert(cert.Certificate, 1, ca.issue(t, extra, key).Certificate[0])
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
		// The leaf, 50 extra certificates and the intermediate, which comes last:
		// trust depends on a certificate that is not listed.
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

// crypto/x509 creates no certificate with these values, but reads them.
func TestSummarizeLimitsText(t *testing.T) {
	cert := &x509.Certificate{
		SerialNumber: new(big.Int).Lsh(big.NewInt(1), 2000),
		Subject:      pkix.Name{Organization: []string{strings.Repeat("o", 200), strings.Repeat("p", 200)}},
	}
	got := summarize(cert)
	if want := "01" + strings.Repeat("0", 253) + "…"; got.Serial != want {
		t.Errorf("serial = %q, want %q", got.Serial, want)
	}
	if want := strings.Repeat("o", 200) + ", " + strings.Repeat("p", 53) + "…"; got.Subject.Organization != want {
		t.Errorf("organization = %q, want %q", got.Subject.Organization, want)
	}
}

func TestCheckLimitsNames(t *testing.T) {
	ca := newTestCA(t)
	template := leafTemplate()
	template.Subject.CommonName = strings.Repeat("é", 257)
	template.Subject.Country = []string{strings.Repeat("é", 257)}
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
	if want := strings.Repeat("é", 255) + "…"; leaf.Subject.Country != want {
		t.Errorf("country of 257 characters = %q, want %q", leaf.Subject.Country, want)
	}
	if want := strings.Repeat("é", 256); leaf.Subject.Organization != want {
		t.Errorf("organization of 256 characters = %q, want it unchanged", leaf.Subject.Organization)
	}
}

// The result is a contract with the edge and with stored records, so this test
// writes out every field and value.
func TestCheckResultFormat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // starts at midnight UTC on 2000-01-01
		caKey, leafKey := ecdsaKey(t), ecdsaKey(t)
		root := caTemplate("Test Root", time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC))
		root.NotBefore = time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)
		rootCert := sign(t, root, nil, caKey.Public(), caKey)
		roots := x509.NewCertPool()
		roots.AddCert(rootCert)

		template := leafTemplate()
		template.Subject = pkix.Name{CommonName: testHost, Organization: []string{"Example Org"}, Country: []string{"DE"}}
		template.DNSNames = []string{testHost}
		for i := range 99 {
			template.IPAddresses = append(template.IPAddresses, net.IPv4(8, 0, 1, byte(i)))
		}
		template.IPAddresses = append(template.IPAddresses, net.ParseIP("2600::1"))
		template.NotBefore = time.Date(1999, 12, 1, 0, 0, 0, 0, time.UTC)
		template.NotAfter = time.Date(2000, 2, 1, 0, 0, 0, 0, time.UTC)
		leafCert := sign(t, template, rootCert, leafKey.Public(), caKey)

		served := tls.Certificate{Certificate: [][]byte{leafCert.Raw}, PrivateKey: leafKey}
		served.Certificate = append(served.Certificate, slices.Repeat([][]byte{rootCert.Raw}, 21)...)
		config := &tls.Config{
			GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
				time.Sleep(48 * time.Millisecond)
				return &served, nil
			},
			MaxVersion:       tls.VersionTLS12,
			CipherSuites:     []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
			CurvePreferences: []tls.CurveID{tls.X25519},
		}
		network := &fakeNetwork{config: config, behavior: map[string]string{"8.0.0.1": "serve", "8.0.0.2": "refuse"}}
		lookup := func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
			if qtype == dnsmessage.TypeAAAA {
				return dnsAnswer{}, errors.New("no answer")
			}
			time.Sleep(100 * time.Millisecond)
			answer, err := staticDNS("8.0.0.1", "8.0.0.2")(ctx, host, qtype)
			answer.cnames = []string{"edge.cdn.net"}
			return answer, err
		}
		checker := &Checker{
			vantage: Vantage{Region: "us-central1", ProbeVersion: "0.1.0", RootBundle: "2026-12-22"},
			roots:   roots, lookup: lookup, dial: network.dial,
		}
		result, err := checker.Check(t.Context(), Request{Host: "WWW.tlswatch-test.com.", Port: 443, Protocol: "tls", RequestID: "r-7f3a"})
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			t.Fatal(err)
		}

		var ips strings.Builder
		for i := range 99 {
			fmt.Fprintf(&ips, ",\n        \"8.0.1.%d\"", i)
		}
		leafSum := fmt.Sprintf("%x", sha256.Sum256(leafCert.Raw))
		rootSum := fmt.Sprintf("%x", sha256.Sum256(rootCert.Raw))
		leafEntry := fmt.Sprintf(`    "%s": {
      "subject": {
        "common_name": "www.tlswatch-test.com",
        "organization": "Example Org",
        "country": "DE"
      },
      "issuer": {
        "common_name": "Test Root",
        "organization": "Test Org",
        "country": "US"
      },
      "serial": "04f1",
      "signature_algorithm": "ECDSA-SHA256",
      "names": [
        "www.tlswatch-test.com"%s
      ],
      "names_omitted": 1,
      "key_algorithm": "ECDSA-P256",
      "not_before": "1999-12-01T00:00:00Z",
      "not_after": "2000-02-01T00:00:00Z"
    }`, leafSum, ips.String())
		rootEntry := fmt.Sprintf(`    "%s": {
      "subject": {
        "common_name": "Test Root",
        "organization": "Test Org",
        "country": "US"
      },
      "issuer": {
        "common_name": "Test Root",
        "organization": "Test Org",
        "country": "US"
      },
      "serial": "01",
      "signature_algorithm": "ECDSA-SHA256",
      "names": [],
      "key_algorithm": "ECDSA-P256",
      "not_before": "1999-01-01T00:00:00Z",
      "not_after": "2001-01-01T00:00:00Z"
    }`, rootSum)
		entries := []string{leafEntry, rootEntry}
		slices.Sort(entries) // encoding/json sorts by fingerprint
		want := fmt.Sprintf(`{
  "schema_version": "1.0",
  "request_id": "r-7f3a",
  "target": {
    "host": "www.tlswatch-test.com",
    "port": 443,
    "protocol": "tls"
  },
  "vantage": {
    "region": "us-central1",
    "probe_version": "0.1.0",
    "root_bundle": "2026-12-22"
  },
  "started_at": "2000-01-01T00:00:00Z",
  "duration_ms": 148,
  "dns": {
    "status": "partial",
    "failed_lookups": [
      "AAAA"
    ],
    "cnames": [
      "edge.cdn.net"
    ],
    "addresses_found": 2,
    "addresses_skipped": 0
  },
  "endpoints": [
    {
      "ip": "8.0.0.1",
      "status": "ok",
      "leaf_sha256": "%s",
      "chain_sha256": [
        "%s"%s
      ],
      "chain_omitted": 2,
      "tls_version": "1.2",
      "cipher": "TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256",
      "key_exchange": "X25519",
      "validation": {
        "trusted": true,
        "name_match": true,
        "in_date": true
      },
      "handshake_ms": 48
    },
    {
      "ip": "8.0.0.2",
      "status": "connect_failed",
      "reason": "connection_refused"
    }
  ],
  "certificates": {
%s
  },
  "certificates_omitted": 0
}`, leafSum, leafSum, strings.Repeat(",\n        \""+rootSum+"\"", 19), strings.Join(entries, ",\n"))
		if string(got) != want {
			t.Errorf("result = %s\nwant %s", got, want)
		}
	})
}
