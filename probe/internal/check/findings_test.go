// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const day = 24 * time.Hour

// site is a hostname with a server behind each address. The servers are real
// TLS servers on in-memory connections, so that a test can run on a fake clock
// and hit a time limit to the second.
type site struct {
	*testing.T
	ca       *testCA
	ecdsa    crypto.Signer
	rsa      crypto.Signer
	addrs    []string
	dials    map[string]func(context.Context) (net.Conn, error)
	labels   map[string]string // certificate names in this test, by fingerprint
	aaaaFail bool
}

// leaf issues a certificate that starts and ends at the given times from now.
func (s *site) leaf(label string, from, to time.Duration, change ...func(*x509.Certificate)) tls.Certificate {
	return s.leafWithKey(label, s.ecdsa, from, to, change...)
}

func (s *site) leafWithKey(label string, key crypto.Signer, from, to time.Duration, change ...func(*x509.Certificate)) tls.Certificate {
	template := leafTemplate()
	template.NotBefore, template.NotAfter = time.Now().Add(from), time.Now().Add(to)
	for _, f := range change {
		f(template)
	}
	cert := s.ca.issue(s.T, template, key)
	s.label(label, cert)
	return cert
}

func (s *site) label(label string, cert tls.Certificate) {
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		s.Fatal(err)
	}
	s.labels[fingerprint(leaf)] = label
}

// serve makes the next address, starting at 8.0.0.1, serve cert.
func (s *site) serve(certs ...tls.Certificate) {
	for _, cert := range certs {
		s.handle(func(conn net.Conn) {
			tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}}).Handshake()
		})
	}
}

// serveUntilCertificate makes the next address send its certificate and then
// call end in place of completing the handshake.
func (s *site) serveUntilCertificate(end func(net.Conn)) {
	cert := s.leaf("bad", -10*day, 80*day)
	s.handle(func(conn net.Conn) {
		tls.Server(conn, &tls.Config{
			Certificates: []tls.Certificate{cert},
			MaxVersion:   tls.VersionTLS12, // the server sends its certificate, then waits
			VerifyConnection: func(tls.ConnectionState) error {
				end(conn)
				return nil
			},
		}).Handshake()
	})
}

func (s *site) handle(handle func(net.Conn)) {
	s.add(func(context.Context) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			conn := &queuedConn{Conn: server, queue: make(chan []byte, 100)}
			defer close(conn.queue)
			go conn.send()
			handle(conn)
			io.Copy(io.Discard, server) // until the probe closes
		}()
		return client, nil
	})
}

// queuedConn writes without waiting for the reader, as a socket does. With a
// plain pipe, a server that sends its certificate and a client that rejects it
// would wait for each other.
type queuedConn struct {
	net.Conn
	queue chan []byte
}

func (c *queuedConn) Write(b []byte) (int, error) {
	c.queue <- bytes.Clone(b)
	return len(b), nil
}

func (c *queuedConn) send() {
	for b := range c.queue {
		c.Conn.Write(b)
	}
}

func (s *site) fail(err error) {
	s.add(func(context.Context) (net.Conn, error) { return nil, err })
}

func (s *site) add(dial func(context.Context) (net.Conn, error)) {
	addr := fmt.Sprintf("8.0.0.%d", len(s.addrs)+1)
	s.addrs = append(s.addrs, addr)
	s.dials[addr] = dial
}

func (s *site) checker() *Checker {
	return &Checker{
		roots: s.ca.roots,
		lookup: func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
			if s.aaaaFail && qtype == dnsmessage.TypeAAAA {
				return dnsAnswer{}, errors.New("no answer")
			}
			return staticDNS(s.addrs...)(ctx, host, qtype)
		},
		dial: func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			dial, ok := s.dials[addr.Addr().String()]
			if !ok {
				return nil, syscall.ENETUNREACH
			}
			return dial(ctx)
		},
	}
}

// describe writes a finding on one line, with addresses 8.0.0.N as N.
func (s *site) describe(f Finding) string {
	var ips []string
	for _, ip := range f.IPs {
		ips = append(ips, strings.TrimPrefix(ip.String(), "8.0.0."))
	}
	text := fmt.Sprintf("%s %s %s [%s]", f.Severity, f.Code, f.Cause, strings.Join(ips, " "))
	if f.LeafSHA256 != "" {
		text += " leaf=" + s.labels[f.LeafSHA256]
	}
	if f.NewerLeafSHA256 != "" {
		text += " newer=" + s.labels[f.NewerLeafSHA256]
	}
	if e := f.ExpiredIntermediate; e != nil {
		text += fmt.Sprintf(" %+v until %s", e.Subject, e.NotAfter.Format(time.DateOnly))
	}
	return strings.ReplaceAll(text, "  ", " ")
}

type findingsTest struct {
	name  string
	setup func(*site)
	want  []string // every finding, in order
}

func runFindingsTests(t *testing.T, tests []findingsTest) {
	ecdsaKey, rsaKey := ecdsaKey(t), rsaKey(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { // starts at midnight UTC on 2000-01-01
				s := &site{
					T: t, ca: newTestCA(t), ecdsa: ecdsaKey, rsa: rsaKey,
					dials: map[string]func(context.Context) (net.Conn, error){}, labels: map[string]string{},
				}
				tt.setup(s)
				var got []string
				for _, f := range mustCheck(t, s.checker()).Findings {
					got = append(got, s.describe(f))
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("findings:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(tt.want, "\n  "))
				}
			})
		})
	}
}

func otherName(c *x509.Certificate) { c.DNSNames = []string{"other.tlswatch-test.com"} }

// leafOnly drops the intermediate from what the host sends.
func leafOnly(cert tls.Certificate) tls.Certificate {
	cert.Certificate = cert.Certificate[:1]
	return cert
}

func TestCertificateFindings(t *testing.T) {
	runFindingsTests(t, []findingsTest{
		{"valid", func(s *site) {
			cert := s.leaf("a", -10*day, 80*day)
			s.serve(cert, cert)
		}, nil},
		{"expired", func(s *site) {
			s.serve(s.leaf("a", -90*day, -time.Second))
		}, []string{"critical cert_expired [1] leaf=a"}},
		{"last second", func(s *site) {
			s.serve(s.leaf("a", -20*day, 0))
		}, []string{"warning cert_expiring_soon [1] leaf=a"}},
		{"last second, checked half a second later", func(s *site) {
			// The verdict must agree with started_at, which has no fraction.
			s.serve(s.leaf("a", -20*day, 0))
			time.Sleep(500 * time.Millisecond)
		}, []string{"warning cert_expiring_soon [1] leaf=a"}},
		{"expired and replaced elsewhere, with another type of key", func(s *site) {
			old := s.leaf("old", -90*day, -day)
			s.serve(old, s.leafWithKey("new", s.rsa, -10*day, 80*day), old)
		}, []string{"critical cert_expired [1 3] leaf=old newer=new"}},
		{"expired, and the other certificate started earlier", func(s *site) {
			s.serve(s.leaf("short", -7*day, -day), s.leaf("long", -10*day, 80*day))
		}, []string{"critical cert_expired [1] leaf=short"}},
		{"expired, and the newer certificate is not valid", func(s *site) {
			s.serve(s.leaf("old", -90*day, -day), s.leaf("new", -10*day, 80*day, otherName))
		}, []string{"critical cert_expired [1] leaf=old", "critical name_mismatch [2] leaf=new"}},
		{"two expired certificates", func(s *site) {
			s.serve(s.leaf("a", -95*day, -5*day), s.leaf("b", -91*day, -day))
		}, []string{"critical cert_expired [1] leaf=a", "critical cert_expired [2] leaf=b"}},
		{"not yet valid", func(s *site) {
			s.serve(s.leaf("a", time.Second, 90*day))
		}, []string{"critical cert_not_yet_valid [1] leaf=a"}},
		{"first second", func(s *site) {
			s.serve(s.leaf("a", 0, 90*day))
		}, nil},
		{"wrong name", func(s *site) {
			s.serve(s.leaf("a", -10*day, 80*day, otherName))
		}, []string{"critical name_mismatch [1] leaf=a"}},
		{"wrong name and expired", func(s *site) {
			s.serve(s.leaf("a", -90*day, -day, otherName))
		}, []string{"critical cert_expired [1] leaf=a", "critical name_mismatch [1] leaf=a"}},

		// Both limits must be passed.
		{"20% of the lifetime left", func(s *site) {
			s.serve(s.leaf("a", -80*day, 20*day))
		}, nil},
		{"just under 20% left", func(s *site) {
			s.serve(s.leaf("a", -80*day-5*time.Second, 20*day))
		}, []string{"warning cert_expiring_soon [1] leaf=a"}},
		{"30 days left", func(s *site) {
			s.serve(s.leaf("a", -335*day, 30*day))
		}, nil},
		{"just under 30 days left", func(s *site) {
			s.serve(s.leaf("a", -335*day, 30*day-time.Second))
		}, []string{"warning cert_expiring_soon [1] leaf=a"}},
		{"certificate from a failed handshake", func(s *site) {
			valid, broken := s.leaf("new", -10*day, 80*day), s.leaf("old", -90*day, -day)
			broken.PrivateKey = failingSigner{s.ecdsa}
			s.serve(valid, broken)
		}, []string{
			"critical cert_expired [2] leaf=old newer=new",
			"warning endpoint_failed failed_after_certificate [2]",
		}},
	})
}

func TestUntrustedChainFindings(t *testing.T) {
	const until = "until 1999-12-31"
	testIntermediate := fmt.Sprintf("%+v", Name{CommonName: "Test Intermediate", Organization: "Test Org"})
	type authority struct {
		cert *x509.Certificate
		key  crypto.Signer
	}
	issue := func(s *site, name string, end time.Duration, parent authority) authority {
		key := ecdsaKey(s.T)
		return authority{sign(s.T, caTemplate(name, time.Now().Add(end)), parent.cert, key.Public(), signerOr(parent.key, key)), key}
	}
	// serve adds a host with a new leaf from issuer, followed by rest.
	serve := func(s *site, issuer authority, rest ...authority) {
		template := leafTemplate()
		template.NotAfter = time.Now().Add(day)
		cert := sign(s.T, template, issuer.cert, s.ecdsa.Public(), issuer.key)
		served := tls.Certificate{Certificate: [][]byte{cert.Raw}, PrivateKey: s.ecdsa}
		for _, a := range rest {
			served.Certificate = append(served.Certificate, a.cert.Raw)
		}
		s.label("a", served)
		s.serve(served)
	}

	runFindingsTests(t, []findingsTest{
		{"self-signed", func(s *site) {
			template := leafTemplate()
			cert := sign(t, template, nil, s.ecdsa.Public(), s.ecdsa)
			served := tls.Certificate{Certificate: [][]byte{cert.Raw}, PrivateKey: s.ecdsa}
			s.label("a", served)
			s.serve(served)
		}, []string{"critical chain_untrusted self_signed [1] leaf=a"}},
		{"incomplete, and complete elsewhere", func(s *site) {
			cert := s.leaf("a", -10*day, 80*day)
			s.serve(cert, leafOnly(cert))
		}, []string{"critical chain_untrusted incomplete [2] leaf=a"}},
		{"incomplete everywhere", func(s *site) {
			cert := leafOnly(s.leaf("a", -10*day, 80*day))
			s.serve(cert, cert, s.leaf("b", -10*day, 80*day))
		}, []string{"critical chain_untrusted likely_incomplete [1 2] leaf=a"}},
		{"incomplete, and complete where the handshake fails", func(s *site) {
			cert := s.leaf("a", -10*day, 80*day)
			broken := cert
			broken.PrivateKey = failingSigner{s.ecdsa}
			s.serve(leafOnly(cert), broken, s.leaf("b", -10*day, 80*day))
		}, []string{
			"critical chain_untrusted likely_incomplete [1] leaf=a",
			"warning endpoint_failed failed_after_certificate [2]",
		}},
		{"leaf sent twice", func(s *site) {
			cert := s.leaf("a", -10*day, 80*day)
			cert.Certificate = [][]byte{cert.Certificate[0], cert.Certificate[0]}
			s.serve(cert)
		}, []string{"critical chain_untrusted likely_incomplete [1] leaf=a"}},
		{"expired intermediate", func(s *site) {
			s.ca.reissueIntermediate(s.T, time.Now().Add(-time.Second))
			cert := s.leaf("a", -10*day, 80*day)
			s.serve(cert, cert)
		}, []string{"critical chain_untrusted expired_intermediate [1 2] leaf=a " + testIntermediate + " " + until}},
		{"expired intermediate on one of two addresses with the same leaf", func(s *site) {
			key, valid := s.ca.key, s.ca.intermediate
			expired := sign(s.T, caTemplate("Test Intermediate", time.Now().Add(-time.Second)), s.ca.root, key.Public(), s.ca.rootKey)
			cert := s.leaf("a", -10*day, 80*day)
			cert2 := cert
			cert2.Certificate = [][]byte{cert.Certificate[0], expired.Raw}
			both := cert
			both.Certificate = [][]byte{cert.Certificate[0], expired.Raw, valid.Raw}
			s.serve(cert, cert2, both)
		}, []string{"critical chain_untrusted expired_intermediate [2] leaf=a " + testIntermediate + " " + until}},
		{"the same leaf with two different expired intermediates", func(s *site) {
			cert := s.leaf("a", -10*day, 80*day)
			for _, ago := range []time.Duration{time.Second, 2 * day} {
				expired := sign(s.T, caTemplate("Test Intermediate", time.Now().Add(-ago)), s.ca.root, s.ca.key.Public(), s.ca.rootKey)
				s.serve(tls.Certificate{Certificate: [][]byte{cert.Certificate[0], expired.Raw}, PrivateKey: s.ecdsa})
			}
		}, []string{
			"critical chain_untrusted expired_intermediate [1] leaf=a " + testIntermediate + " " + until,
			"critical chain_untrusted expired_intermediate [2] leaf=a " + testIntermediate + " until 1999-12-30",
		}},
		{"expired intermediate that the result does not list", func(s *site) {
			root := issue(s, "Private Root", day, authority{})
			lower := issue(s, "Lower", -time.Second, root)
			serve(s, lower, append(slices.Repeat([]authority{root}, maxListedChain), lower)...)
		}, []string{"critical chain_untrusted expired_intermediate [1] leaf=a {CommonName:Lower Organization:Test Org Country:} " + until}},
		{"expired certificate whose replacement is not valid yet", func(s *site) {
			root := issue(s, "Private Root", day, authority{})
			lower := issue(s, "Lower", -time.Second, root)
			future := caTemplate("Lower", time.Now().Add(2*day))
			future.NotBefore = time.Now().Add(day)
			replacement := authority{cert: sign(s.T, future, root.cert, lower.key.Public(), root.key)}
			serve(s, lower, lower, replacement)
		}, []string{"critical chain_untrusted expired_intermediate [1] leaf=a {CommonName:Lower Organization:Test Org Country:} " + until}},
		{"expired certificate further up", func(s *site) {
			root := issue(s, "Private Root", day, authority{})
			upper := issue(s, "Upper", -time.Second, root)
			lower := issue(s, "Lower", day, upper)
			serve(s, lower, upper, lower)
		}, []string{"critical chain_untrusted expired_intermediate [1] leaf=a {CommonName:Upper Organization:Test Org Country:} " + until}},
		{"two expired certificates, the one nearest the leaf counts", func(s *site) {
			root := issue(s, "Private Root", day, authority{})
			upper := issue(s, "Upper", -time.Second, root)
			lower := issue(s, "Lower", -time.Second, upper)
			serve(s, lower, upper, lower)
		}, []string{"critical chain_untrusted expired_intermediate [1] leaf=a {CommonName:Lower Organization:Test Org Country:} " + until}},
		{"expired certificate that the leaf does not lead to", func(s *site) {
			root := issue(s, "Private Root", day, authority{})
			lower := issue(s, "Lower", day, root)
			serve(s, lower, lower, issue(s, "Unrelated", -time.Second, root))
		}, []string{"critical chain_untrusted other [1] leaf=a"}},
		{"expired certificate with a replacement", func(s *site) {
			root := issue(s, "Private Root", day, authority{})
			expired := issue(s, "Lower", -time.Second, root)
			serve(s, expired, expired, issue(s, "Lower", day, root))
		}, []string{"critical chain_untrusted other [1] leaf=a"}},
		{"expired root", func(s *site) {
			root := issue(s, "Private Root", -time.Second, authority{})
			lower := issue(s, "Lower", day, root)
			serve(s, lower, lower, root)
		}, []string{"critical chain_untrusted other [1] leaf=a"}},
		{"two certificates that issued each other", func(s *site) {
			one := issue(s, "One", day, authority{&x509.Certificate{Subject: pkix.Name{CommonName: "Two", Organization: []string{"Test Org"}, Country: []string{"US"}}}, s.ca.rootKey})
			serve(s, one, one, issue(s, "Two", day, one))
		}, []string{"critical chain_untrusted other [1] leaf=a"}},
	})
}

// signerOr returns the parent's key, or own for a self-signed certificate.
func signerOr(parent, own crypto.Signer) crypto.Signer {
	if parent == nil {
		return own
	}
	return parent
}

func TestComparedCertificateFindings(t *testing.T) {
	runFindingsTests(t, []findingsTest{
		{"older", func(s *site) {
			older := s.leaf("old", -10*day-time.Second, 80*day)
			s.serve(older, s.leaf("new", -10*day, 80*day), older)
		}, []string{"warning older_cert_served [1 3] leaf=old newer=new"}},
		{"older and expiring soon", func(s *site) {
			s.serve(s.leaf("old", -80*day, 9*day), s.leaf("new", -10*day, 80*day))
		}, []string{
			"warning older_cert_served [1] leaf=old newer=new",
			"warning cert_expiring_soon [1] leaf=old",
		}},
		{"three generations", func(s *site) {
			s.serve(s.leaf("middle", -20*day, 70*day), s.leaf("new", -10*day, 80*day), s.leaf("old", -30*day, 60*day))
		}, []string{
			"warning older_cert_served [1] leaf=middle newer=new",
			"warning older_cert_served [3] leaf=old newer=new",
		}},
		{"RSA and ECDSA pair", func(s *site) {
			s.serve(s.leaf("ecdsa", -20*day, 70*day), s.leafWithKey("rsa", s.rsa, -10*day, 80*day))
		}, []string{"information leaf_differs [1 2]"}},
		{"RSA keys of different sizes", func(s *site) {
			larger, err := rsa.GenerateKey(rand.Reader, 3072)
			if err != nil {
				s.Fatal(err)
			}
			s.serve(s.leafWithKey("old", s.rsa, -20*day, 70*day), s.leafWithKey("new", larger, -10*day, 80*day))
		}, []string{"warning older_cert_served [1] leaf=old newer=new"}},
		{"different certificates with the same start", func(s *site) {
			s.serve(s.leaf("a", -10*day, 80*day), s.leaf("b", -10*day, 80*day), s.leaf("old", -20*day, 70*day))
		}, []string{
			"warning older_cert_served [3] leaf=old newer=a",
			"information leaf_differs [1 2]",
		}},

		// Installing the newer certificate would break these hosts.
		{"newer but expired", func(s *site) {
			s.serve(s.leaf("a", -20*day, 70*day), s.leaf("new", -10*day, -day))
		}, []string{"critical cert_expired [2] leaf=new"}},
		{"newer but not yet valid", func(s *site) {
			s.serve(s.leaf("a", -20*day, 70*day), s.leaf("new", day, 90*day))
		}, []string{"critical cert_not_yet_valid [2] leaf=new"}},
		{"newer but for another name", func(s *site) {
			s.serve(s.leaf("a", -20*day, 70*day), s.leaf("new", -10*day, 80*day, otherName))
		}, []string{"critical name_mismatch [2] leaf=new"}},
		{"newer but untrusted", func(s *site) {
			s.serve(s.leaf("a", -20*day, 70*day), leafOnly(s.leaf("new", -10*day, 80*day)))
		}, []string{"critical chain_untrusted likely_incomplete [2] leaf=new"}},
		{"newer but its handshake fails", func(s *site) {
			broken := s.leaf("new", -10*day, 80*day)
			broken.PrivateKey = failingSigner{s.ecdsa}
			s.serve(s.leaf("a", -20*day, 70*day), broken)
		}, []string{"warning endpoint_failed failed_after_certificate [2]"}},

		{"older, but its handshake fails", func(s *site) {
			broken := s.leaf("old", -20*day, 70*day)
			broken.PrivateKey = failingSigner{s.ecdsa}
			s.serve(s.leaf("a", -10*day, 80*day), broken)
		}, []string{"warning endpoint_failed failed_after_certificate [2]"}},
		{"older, and for another name", func(s *site) {
			s.serve(s.leaf("a", -10*day, 80*day), s.leaf("old", -20*day, 70*day, otherName))
		}, []string{"critical name_mismatch [2] leaf=old"}},
		{"older, and untrusted", func(s *site) {
			s.serve(s.leaf("a", -10*day, 80*day), leafOnly(s.leaf("old", -20*day, 70*day)))
		}, []string{
			"critical chain_untrusted likely_incomplete [2] leaf=old",
			"warning older_cert_served [2] leaf=old newer=a",
		}},
	})
}

func TestAddressFindings(t *testing.T) {
	alert := func(conn net.Conn) {
		conn.Read(make([]byte, 4096))
		conn.Write([]byte{21, 3, 3, 0, 2, 2, 40})
	}
	failures := []struct {
		reason, cause string
		setup         func(*site)
	}{
		{"connect_timeout", "no_answer", func(s *site) {
			s.add(func(ctx context.Context) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() })
		}},
		{"unreachable", "no_answer", func(s *site) { s.fail(os.NewSyscallError("connect", syscall.EHOSTUNREACH)) }},
		{"connection_refused", "refused", func(s *site) { s.fail(syscall.ECONNREFUSED) }},
		{"connection_reset", "refused", func(s *site) { s.fail(syscall.ECONNRESET) }},
		{"not_tls", "not_tls", func(s *site) {
			s.handle(func(conn net.Conn) {
				conn.Read(make([]byte, 4096))
				io.WriteString(conn, "HTTP/1.1 400 Bad Request\r\n\r\n")
			})
		}},
		{"certificate_unreadable", "certificate_unreadable", func(s *site) {
			cert := leafOnly(s.leaf("bad", -10*day, 80*day))
			// A negative serial number, as in TestCheckReportsFailure.
			cert.Certificate = [][]byte{bytes.Replace(cert.Certificate[0], []byte{2, 2, 0x04, 0xf1}, []byte{2, 2, 0x84, 0xf1}, 1)}
			s.serve(cert)
		}},
		{"chain_too_large", "certificate_unreadable", func(s *site) {
			cert := s.leaf("bad", -10*day, 80*day)
			cert.Certificate = append(cert.Certificate, slices.Repeat([][]byte{s.ca.root.Raw}, 110<<10/len(s.ca.root.Raw))...)
			s.serve(cert)
		}},
		{"alert_internal_error", "failed_after_certificate", func(s *site) {
			cert := s.leaf("bad", -10*day, 80*day)
			cert.PrivateKey = failingSigner{s.ecdsa}
			s.serve(cert)
		}},
		{"handshake_error", "failed_after_certificate", func(s *site) {
			cert := s.leaf("bad", -10*day, 80*day)
			cert.PrivateKey = ecdsaKey(s.T)
			s.serve(cert)
		}},
		{"handshake_error", "unknown", func(s *site) {
			s.handle(func(conn net.Conn) {
				conn.Read(make([]byte, 4096))
				conn.Write([]byte{22, 3, 3, 0, 4, 14, 0, 0, 0}) // a message out of order
			})
		}},
		{"handshake_timeout", "handshake_failed", func(s *site) { s.handle(func(net.Conn) {}) }},
		{"connection_closed", "handshake_failed", func(s *site) {
			s.handle(func(conn net.Conn) { conn.Read(make([]byte, 4096)); conn.Close() })
		}},
		{"handshake_timeout", "handshake_failed", func(s *site) {
			s.serveUntilCertificate(func(conn net.Conn) { io.Copy(io.Discard, conn) }) // until the probe gives up
		}},
		{"connection_closed", "handshake_failed", func(s *site) {
			s.serveUntilCertificate(func(conn net.Conn) { conn.Close() })
		}},
		{"alert_handshake_failure", "handshake_failed", func(s *site) { s.handle(alert) }},
	}
	ok := func(s *site) { s.serve(s.leaf("a", -10*day, 80*day)) }
	reason := func(s *site, address int, want string) {
		if got := mustCheck(s.T, s.checker()).Endpoints[address].Reason; got != want {
			s.Errorf("reason = %q, want %q", got, want)
		}
	}

	var tests []findingsTest
	for _, f := range failures {
		tests = append(tests,
			findingsTest{f.reason + ", another address is ok", func(s *site) { ok(s); f.setup(s); reason(s, 1, f.reason) },
				[]string{"warning endpoint_failed " + f.cause + " [2]"}},
			findingsTest{f.reason + ", no address is ok", func(s *site) { f.setup(s) },
				[]string{"critical all_endpoints_failed " + f.cause + " [1]"}},
		)
	}
	runFindingsTests(t, append(tests,
		findingsTest{"not public", func(s *site) {
			ok(s)
			s.addrs = append(s.addrs, "192.168.0.1")
		}, []string{"warning endpoint_blocked [192.168.0.1]"}},
		findingsTest{"not public, and the other failed", func(s *site) {
			s.fail(syscall.ECONNREFUSED)
			s.addrs = append(s.addrs, "192.168.0.1")
		}, []string{"critical all_endpoints_failed refused [1]", "warning endpoint_blocked [192.168.0.1]"}},
		findingsTest{"not tested", func(s *site) {
			ok(s)
			s.addrs = append(s.addrs, "2600::1")
		}, nil},
		findingsTest{"only the AAAA lookup failed", func(s *site) {
			ok(s)
			s.aaaaFail = true
		}, []string{"warning dns_partial []"}},
	))
}

// The time zone in a certificate can push a date outside the years that JSON can
// hold. One host must not be able to hide the results of the others that way.
func TestCheckEncodesCertificateDates(t *testing.T) {
	ca := newTestCA(t)
	key, issuerKey := ecdsaKey(t), ecdsaKey(t)
	good := ca.issue(t, leafTemplate(), key)
	issuer := sign(t, caTemplate("Private CA", time.Now().Add(day)), ca.root, issuerKey.Public(), ca.rootKey)
	leaf := sign(t, leafTemplate(), issuer, key.Public(), issuerKey)

	tests := []struct {
		name               string
		start, end         string // as the intermediate has them
		wantStart, wantEnd string
		wantExpired        bool
	}{
		{"before the year 0", "00000101000000+0100", "00000101000000+0100", "0000-01-01T00:00:00Z", "0000-01-01T00:00:00Z", true},
		{"in the year 0", "00000601000000+0100", "00000602000000+0100", "0000-05-31T23:00:00Z", "0000-06-01T23:00:00Z", true},
		{"after the year 9999", "99991231235959-0100", "99991231235959-0100", "9999-12-31T23:59:59Z", "9999-12-31T23:59:59Z", false},
		{"in the year 9999", "20200601000000+0100", "99990601000000+0100", "2020-05-31T23:00:00Z", "9999-05-31T23:00:00Z", false},
		{"expired, in another time zone", "20200601000000+0100", "20210601000000+0100", "2020-05-31T23:00:00Z", "2021-05-31T23:00:00Z", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			served := tls.Certificate{Certificate: [][]byte{leaf.Raw, withDates(t, issuer.Raw, tt.start, tt.end)}, PrivateKey: key}
			network := testNetwork{
				"8.0.0.1": serveTLS(t, &tls.Config{Certificates: []tls.Certificate{good}}),
				"8.0.0.2": serveTLS(t, &tls.Config{Certificates: []tls.Certificate{served}}),
			}
			result := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1", "8.0.0.2"), dial: network.dial})
			if _, err := json.Marshal(result); err != nil {
				t.Errorf("encoding the result: %v", err)
			}
			sums := result.Endpoints[1].ChainSHA256
			if len(sums) != 2 {
				t.Fatalf("endpoint = %q with %d certificates, want 2", outcome(result.Endpoints[1]), len(sums))
			}
			got := result.Certificates[sums[1]]
			if start, end := got.NotBefore.Format(time.RFC3339), got.NotAfter.Format(time.RFC3339); start != tt.wantStart || end != tt.wantEnd {
				t.Errorf("certificate = %s to %s, want %s to %s", start, end, tt.wantStart, tt.wantEnd)
			}
			expired := result.Findings[0].ExpiredIntermediate
			if (expired != nil) != tt.wantExpired {
				t.Fatalf("expired intermediate = %+v, want one: %t", expired, tt.wantExpired)
			}
			if expired != nil && expired.NotAfter.Format(time.RFC3339) != tt.wantEnd {
				t.Errorf("expired intermediate ends %v, want %s", expired.NotAfter, tt.wantEnd)
			}
		})
	}
}

// withDates returns the certificate in der with other dates, which
// CreateCertificate would refuse. Its signature is then broken, so the chain is
// untrusted.
func withDates(t *testing.T, der []byte, start, end string) []byte {
	t.Helper()
	parts := func(der []byte) (parts []asn1.RawValue) {
		if _, err := asn1.Unmarshal(der, &parts); err != nil {
			t.Fatal(err)
		}
		return parts
	}
	join := func(parts []asn1.RawValue) asn1.RawValue {
		der, err := asn1.Marshal(parts)
		if err != nil {
			t.Fatal(err)
		}
		return asn1.RawValue{FullBytes: der}
	}
	cert := parts(der)
	body := parts(cert[0].FullBytes)
	// The dates come after the version, serial number, algorithm and issuer.
	body[4] = join([]asn1.RawValue{
		{Tag: asn1.TagGeneralizedTime, Bytes: []byte(start)},
		{Tag: asn1.TagGeneralizedTime, Bytes: []byte(end)},
	})
	cert[0] = join(body)
	return join(cert).FullBytes
}

// The page shows the findings in this order.
func TestFindingsOrder(t *testing.T) {
	runFindingsTests(t, []findingsTest{
		{"an address is ok", func(s *site) {
			s.aaaaFail = true
			selfSigned := sign(s.T, leafTemplate(), nil, s.ecdsa.Public(), s.ecdsa)
			expiredChain := *s.ca
			expiredChain.reissueIntermediate(s.T, time.Now().Add(-time.Second))
			complete := s.leaf("complete", -10*day, 80*day)

			s.serve(s.leafWithKey("rsa", s.rsa, -10*day, 80*day), complete) // 1, 2
			s.addrs = append(s.addrs, "192.168.0.1")                        // counts as 3
			s.handle(func(net.Conn) {})                                     // 4
			s.fail(syscall.ECONNREFUSED)                                    // 5
			s.fail(syscall.EHOSTUNREACH)                                    // 6
			s.serve(
				s.leaf("old", -80*day, 9*day),                                               // 7
				expiredChain.issue(s.T, leafTemplate(), s.ecdsa),                            // 8
				leafOnly(s.leaf("lone", -10*day, 80*day)),                                   // 9
				leafOnly(complete),                                                          // 10
				tls.Certificate{Certificate: [][]byte{selfSigned.Raw}, PrivateKey: s.ecdsa}, // 11
				s.leaf("other", -10*day, 80*day, otherName),                                 // 12
				s.leaf("future", day, 90*day),                                               // 13
				s.leaf("replaced", -90*day, -day),                                           // 14
				s.leaf("expired", -5*day, -day),                                             // 15
			)
		}, []string{
			"critical cert_expired [15] leaf=expired",
			"critical cert_expired [14] leaf=replaced newer=rsa",
			"critical cert_not_yet_valid [13] leaf=future",
			"critical name_mismatch [12] leaf=other",
			"critical chain_untrusted self_signed [11] leaf=",
			"critical chain_untrusted incomplete [10] leaf=complete",
			"critical chain_untrusted likely_incomplete [9] leaf=lone",
			"critical chain_untrusted expired_intermediate [8] leaf= {CommonName:Test Intermediate Organization:Test Org Country:} until 1999-12-31",
			"warning older_cert_served [7] leaf=old newer=complete",
			"warning cert_expiring_soon [7] leaf=old",
			"warning endpoint_failed no_answer [6]",
			"warning endpoint_failed refused [5]",
			"warning endpoint_failed handshake_failed [4]",
			"warning endpoint_blocked [192.168.0.1]",
			"warning dns_partial []",
			"information leaf_differs [1 2]",
		}},
		{"no address is ok", func(s *site) {
			cert := s.leaf("a", -90*day, -day)
			cert.PrivateKey = failingSigner{s.ecdsa}
			s.serve(cert)
			s.fail(syscall.ECONNREFUSED)
		}, []string{
			"critical all_endpoints_failed refused [2]",
			"critical all_endpoints_failed failed_after_certificate [1]",
			"critical cert_expired [1] leaf=a",
		}},
	})
}

func TestDNSFindings(t *testing.T) {
	tests := []struct {
		name   string
		answer dnsAnswer
		err    error
		want   string
	}{
		{"name does not exist", dnsAnswer{}, nil, "critical dns_name_not_found"},
		{"no addresses", dnsAnswer{nameExists: true}, nil, "critical dns_no_addresses"},
		{"lookup failed", dnsAnswer{}, errors.New("no answer"), "warning dns_lookup_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := func(context.Context, string, dnsmessage.Type) (dnsAnswer, error) { return tt.answer, tt.err }
			got, err := json.Marshal(mustCheck(t, &Checker{lookup: lookup}).Findings)
			severity, code, _ := strings.Cut(tt.want, " ")
			if want := fmt.Sprintf(`[{"code":%q,"severity":%q,"ips":[]}]`, code, severity); err != nil || string(got) != want {
				t.Errorf("findings = %s, %v, want %s", got, err, want)
			}
		})
	}
}
