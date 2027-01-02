// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func FuzzDNSResponse(f *testing.F) {
	const id = 7
	question := dnsmessage.Question{
		Name: dnsmessage.MustNewName(testHost + "."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET,
	}
	for _, answers := range [][]dnsmessage.Resource{
		nil,
		{a(testHost+".", "8.0.0.1")},
		{cname(testHost+".", "edge.cdn.net."), a("edge.cdn.net.", "8.0.0.1"), aaaa("edge.cdn.net.", "2600::1")},
		{cname(testHost+".", testHost+".")},
	} {
		msg := dnsmessage.Message{
			Header:    dnsmessage.Header{ID: id, Response: true},
			Questions: []dnsmessage.Question{question},
			Answers:   answers,
		}
		seed, err := msg.Pack()
		if err != nil {
			f.Fatal(err)
		}
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, msg []byte) {
		if _, ok := matchResponse(msg, id, question); !ok {
			return
		}
		answer, err := parseAnswer(msg, question)
		if err != nil {
			return
		}
		if len(answer.cnames) > maxCNAMEs {
			t.Errorf("CNAME path has %d names, want at most %d", len(answer.cnames), maxCNAMEs)
		}
		for _, addr := range answer.addrs {
			if !addr.Is4() {
				t.Errorf("A lookup returned %v", addr)
			}
		}
	})
}

func FuzzCertificate(f *testing.F) {
	for _, seed := range fuzzCertificates(f) {
		f.Add(seed)
	}
	// Issued by whatever name the input has, so that the input is on its path.
	other := leafTemplate()
	f.Fuzz(func(t *testing.T, der []byte) {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return
		}
		summary := summarize(cert, testHost)
		if len(summary.Names) > maxListedNames {
			t.Errorf("%d names listed, want at most %d", len(summary.Names), maxListedNames)
		}
		// Not through describe, which would recover a panic and hide it. The input
		// is the leaf, then the issuer of a leaf.
		other.RawIssuer = cert.RawSubject
		for _, chain := range [][]*x509.Certificate{{cert, other, cert}, {other, cert, cert}} {
			facts := newLeafFacts(chain, validate(chain, testHost, x509.NewCertPool(), time.Now()), time.Now())
			// One value that JSON cannot hold would lose the whole result.
			if _, err := json.Marshal([]any{summary, facts.expiredIntermediate}); err != nil {
				t.Errorf("encoding the summary and the expired intermediate: %v", err)
			}
		}
	})
}

func fuzzCertificates(f *testing.F) [][]byte {
	f.Helper()
	ca := caTemplate("Fuzz CA", time.Now().Add(time.Hour))
	leaf := leafTemplate()
	leaf.PermittedDNSDomains = []string{"tlswatch-test.com"}
	var seeds [][]byte
	for _, pair := range []struct{ template, issuer *x509.Certificate }{{ca, ca}, {leaf, leaf}, {leaf, ca}} {
		for _, key := range []crypto.Signer{ecdsaKey(f), rsaKey(f)} {
			der, err := x509.CreateCertificate(rand.Reader, pair.template, pair.issuer, key.Public(), key)
			if err != nil {
				f.Fatal(err)
			}
			seeds = append(seeds, der)
		}
	}
	return seeds
}
