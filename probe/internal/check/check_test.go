// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/x509roots/fallback/bundle"
	"golang.org/x/net/dns/dnsmessage"
)

// testNetwork maps public addresses to local listeners, so that the vetting
// rules and port 443 stay in force during tests.
type testNetwork map[string]string

// refused stands for an address that refuses connections. A port that was
// closed for this purpose could be reused by another server.
const refused = "refused"

func (n testNetwork) dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	local, ok := n[addr.Addr().String()]
	if !ok || addr.Port() != 443 {
		return nil, fmt.Errorf("unexpected connection to %v", addr)
	}
	if local == refused {
		return nil, &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	}
	return dialTCP(ctx, netip.MustParseAddrPort(local))
}

// staticDNS answers every lookup with the same addresses.
func staticDNS(addrs ...string) lookupFunc {
	return func(_ context.Context, _ string, qtype dnsmessage.Type) (dnsAnswer, error) {
		answer := dnsAnswer{nameExists: true}
		for _, s := range addrs {
			if addr := netip.MustParseAddr(s); addr.Is4() == (qtype == dnsmessage.TypeA) {
				answer.addrs = append(answer.addrs, addr)
			}
		}
		return answer, nil
	}
}

func mustCheck(t *testing.T, c *Checker) *Result {
	t.Helper()
	result, err := c.Check(t.Context(), Request{Hostname: testHost, Port: 443, Protocol: "tls"})
	if err != nil {
		t.Fatalf("Check(%q) error: %v", testHost, err)
	}
	return result
}

// serve runs handle for each connection and returns the listener's address.
func serve(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(10 * time.Second))
				handle(conn)
			}()
		}
	}()
	return ln.Addr().String()
}

func serveTLS(t *testing.T, config *tls.Config) string {
	t.Helper()
	return serve(t, func(conn net.Conn) {
		server := tls.Server(conn, config)
		if server.Handshake() == nil {
			io.Copy(io.Discard, server) // until the probe closes
		}
	})
}

func TestCheckReadsCertificate(t *testing.T) {
	ca := newTestCA(t)
	key, rsaKey := ecdsaKey(t), rsaKey(t)
	leaf := func(change func(*x509.Certificate)) tls.Certificate {
		template := leafTemplate()
		change(template)
		return ca.issue(t, template, key)
	}
	unchanged := func(*x509.Certificate) {}
	valid, validRSA := leaf(unchanged), ca.issue(t, leafTemplate(), rsaKey)

	withoutIntermediate := valid
	withoutIntermediate.Certificate = valid.Certificate[:1]
	sha1Only := validRSA
	sha1Only.SupportedSignatureAlgorithms = []tls.SignatureScheme{tls.PKCS1WithSHA1}

	expiredIntermediate := *ca
	expiredIntermediate.reissueIntermediate(t, time.Now().Add(-time.Hour))

	expiredLeaf := leafTemplate()
	expiredLeaf.NotBefore, expiredLeaf.NotAfter = time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour)
	expiredAfterLeaf := expiredIntermediate.issue(t, expiredLeaf, key)

	allValid := Validation{Trusted: true, NameMatch: true, InDate: true}
	tests := []struct {
		name        string
		config      *tls.Config
		want        Validation
		wantVersion string
		wantKex     string
	}{
		{
			name:   "valid",
			config: &tls.Config{Certificates: []tls.Certificate{valid}},
			want:   allValid, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "expired but trusted",
			config: &tls.Config{Certificates: []tls.Certificate{leaf(func(c *x509.Certificate) {
				c.NotBefore, c.NotAfter = time.Now().Add(-48*time.Hour), time.Now().Add(-time.Minute)
			})}},
			want: Validation{Trusted: true, NameMatch: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "not yet valid but trusted",
			config: &tls.Config{Certificates: []tls.Certificate{leaf(func(c *x509.Certificate) {
				c.NotBefore, c.NotAfter = time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)
			})}},
			want: Validation{Trusted: true, NameMatch: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name:   "untrusted issuer",
			config: &tls.Config{Certificates: []tls.Certificate{newTestCA(t).issue(t, leafTemplate(), key)}},
			want:   Validation{NameMatch: true, InDate: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name:   "missing intermediate",
			config: &tls.Config{Certificates: []tls.Certificate{withoutIntermediate}},
			want:   Validation{NameMatch: true, InDate: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name:   "expired intermediate",
			config: &tls.Config{Certificates: []tls.Certificate{expiredIntermediate.issue(t, leafTemplate(), key)}},
			want:   Validation{NameMatch: true, InDate: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name:   "intermediate that expired after the leaf",
			config: &tls.Config{Certificates: []tls.Certificate{expiredAfterLeaf}},
			want:   Validation{NameMatch: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			// Trust is a statement about now, not about the leaf's end date.
			name: "intermediate that ends before the leaf",
			config: &tls.Config{Certificates: []tls.Certificate{leaf(func(c *x509.Certificate) {
				c.NotAfter = time.Now().Add(48 * time.Hour)
			})}},
			want: allValid, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "for clients only",
			config: &tls.Config{Certificates: []tls.Certificate{leaf(func(c *x509.Certificate) {
				c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
			})}},
			want: Validation{NameMatch: true, InDate: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "certificate chosen by SNI",
			config: &tls.Config{GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				if hello.ServerName != testHost {
					return nil, fmt.Errorf("SNI = %q, want %q", hello.ServerName, testHost)
				}
				return &valid, nil
			}},
			want: allValid, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "wrong name",
			config: &tls.Config{Certificates: []tls.Certificate{leaf(func(c *x509.Certificate) {
				c.DNSNames = []string{"other.tlswatch-test.com"}
			})}},
			want: Validation{Trusted: true, InDate: true}, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "TLS 1.0",
			config: &tls.Config{
				Certificates: []tls.Certificate{valid},
				MinVersion:   tls.VersionTLS10, MaxVersion: tls.VersionTLS10,
				CurvePreferences: []tls.CurveID{tls.CurveP256},
			},
			want: allValid, wantVersion: "1.0", wantKex: "P256",
		},
		{
			name: "RSA key exchange with 3DES only",
			config: &tls.Config{
				Certificates: []tls.Certificate{validRSA},
				MinVersion:   tls.VersionTLS10, MaxVersion: tls.VersionTLS12,
				CipherSuites: []uint16{tls.TLS_RSA_WITH_3DES_EDE_CBC_SHA},
			},
			want: allValid, wantVersion: "1.2", wantKex: "RSA",
		},
		{
			name: "SHA-1 signatures only",
			config: &tls.Config{
				Certificates: []tls.Certificate{sha1Only}, MaxVersion: tls.VersionTLS12,
				CurvePreferences: []tls.CurveID{tls.X25519},
			},
			want: allValid, wantVersion: "1.2", wantKex: "X25519",
		},
		{
			name: "client certificate required, TLS 1.3",
			config: &tls.Config{
				Certificates: []tls.Certificate{valid}, ClientAuth: tls.RequireAnyClientCert,
			},
			want: allValid, wantVersion: "1.3", wantKex: "X25519MLKEM768",
		},
		{
			name: "client certificate required, TLS 1.2",
			config: &tls.Config{
				Certificates: []tls.Certificate{valid}, ClientAuth: tls.RequireAnyClientCert,
				MaxVersion: tls.VersionTLS12, CurvePreferences: []tls.CurveID{tls.X25519},
			},
			want: allValid, wantVersion: "1.2", wantKex: "X25519",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			network := testNetwork{"8.0.0.1": serveTLS(t, tt.config)}
			got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
			if got.Status != StatusOK || got.Validation == nil {
				t.Fatalf("status = %q (%s), want ok with a certificate", got.Status, got.Reason)
			}
			if *got.Validation != tt.want {
				t.Errorf("validation = %+v, want %+v", *got.Validation, tt.want)
			}
			if got.TLSVersion != tt.wantVersion || got.KeyExchange != tt.wantKex {
				t.Errorf("TLS version, key exchange = %s, %s, want %s, %s", got.TLSVersion, got.KeyExchange, tt.wantVersion, tt.wantKex)
			}
		})
	}
}

// failingSigner makes a server send its certificate and then an alert.
type failingSigner struct{ crypto.Signer }

func (failingSigner) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("cannot sign")
}

func TestCheckReportsFailure(t *testing.T) {
	ca := newTestCA(t)
	key := ecdsaKey(t)
	valid := ca.issue(t, leafTemplate(), key)

	wrongKey := valid
	wrongKey.PrivateKey = ecdsaKey(t)

	cannotSign := valid
	cannotSign.PrivateKey = failingSigner{key}
	// More than the probe reads, and less than crypto/tls accepts.
	longChain := valid
	longChain.Certificate = append(slices.Clone(valid.Certificate), certificateOfSize(t, 200<<10))
	// More than crypto/tls accepts.
	hugeChain := valid
	hugeChain.Certificate = append(slices.Clone(valid.Certificate), slices.Repeat([][]byte{ca.root.Raw}, 262144/len(ca.root.Raw))...)

	manyNames := leafTemplate()
	for i := range 4000 {
		manyNames.DNSNames = append(manyNames.DNSNames, fmt.Sprintf("host-%d.tlswatch-test.com", i))
	}

	// CreateCertificate refuses a negative serial number, so change the sign
	// bit in the encoding: INTEGER, length 2, 0x04f1.
	negativeSerial := valid
	leafDER := bytes.Replace(valid.Certificate[0], []byte{0x02, 0x02, 0x04, 0xf1}, []byte{0x02, 0x02, 0x84, 0xf1}, 1)
	negativeSerial.Certificate = [][]byte{leafDER}

	tests := []struct {
		name       string
		server     string
		wantStatus Status
		wantReason string
		wantCert   bool
	}{
		{"closed port", refused, StatusConnectFailed, "connection_refused", false},
		{"plain HTTP", serve(t, func(c net.Conn) {
			c.Read(make([]byte, 1))
			io.WriteString(c, "HTTP/1.1 400 Bad Request\r\n\r\n")
			io.Copy(io.Discard, c)
		}), StatusTLSFailed, "not_tls", false},
		{"closed during the handshake", serve(t, func(c net.Conn) {
			c.Read(make([]byte, 4096))
		}), StatusTLSFailed, "connection_closed", false},
		// What a server limited to DHE key exchange answers.
		{"no common cipher", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{valid}, MaxVersion: tls.VersionTLS12,
			CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_128_CBC_SHA},
		}), StatusTLSFailed, "alert_handshake_failure", false},
		{"negative serial number", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{negativeSerial},
		}), StatusTLSFailed, "certificate_unreadable", false},
		{"chain over the size limit", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{ca.issue(t, manyNames, key)},
		}), StatusTLSFailed, "chain_too_large", false},
		{"handshake over the size limit", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{longChain},
		}), StatusTLSFailed, "chain_too_large", false},
		{"chain over the limit of crypto/tls", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{hugeChain},
		}), StatusTLSFailed, "chain_too_large", false},
		{"alert after the certificate", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{cannotSign},
		}), StatusTLSFailed, "alert_internal_error", true},
		{"alert without a name", serve(t, func(c net.Conn) {
			c.Read(make([]byte, 1))
			c.Write([]byte{21, 3, 3, 0, 2, 2, 200})
			io.Copy(io.Discard, c)
		}), StatusTLSFailed, "alert_200", false},
		// Browsers cannot connect either, so a certificate alone is not ok.
		{"private key does not match", serveTLS(t, &tls.Config{
			Certificates: []tls.Certificate{wrongKey},
		}), StatusTLSFailed, "handshake_error", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			network := testNetwork{"8.0.0.1": tt.server}
			got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
			if got.Status != tt.wantStatus || got.Reason != tt.wantReason {
				t.Errorf("status = %q (%s), want %q (%s)", got.Status, got.Reason, tt.wantStatus, tt.wantReason)
			}
			if hasCert := got.LeafSHA256 != ""; hasCert != tt.wantCert {
				t.Errorf("certificate reported = %t, want %t", hasCert, tt.wantCert)
			}
		})
	}
}

func TestCheckLimitsChainSize(t *testing.T) {
	ca := newTestCA(t)
	for _, tt := range []struct {
		size int
		want string
	}{
		{100 << 10, "ok"},
		{100<<10 + 1, "tls_failed chain_too_large"},
	} {
		served := ca.issue(t, leafTemplate(), ecdsaKey(t))
		left := tt.size - len(served.Certificate[0]) - len(served.Certificate[1])
		served.Certificate = append(served.Certificate, certificateOfSize(t, left))
		network := testNetwork{"8.0.0.1": serveTLS(t, &tls.Config{Certificates: []tls.Certificate{served}})}
		got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
		if outcome(got) != tt.want {
			t.Errorf("chain of %d bytes = %q, want %q", tt.size, outcome(got), tt.want)
		}
	}
}

// certificateOfSize returns a certificate with exactly size bytes. An Ed25519
// signature, unlike an ECDSA one, always has the same length.
func certificateOfSize(t *testing.T, size int) []byte {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	padding := size - 1000
	for range 3 {
		template := leafTemplate()
		template.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{1, 2, 3}, Value: make([]byte, padding)}}
		cert := sign(t, template, nil, key.Public(), key)
		if len(cert.Raw) == size {
			return cert.Raw
		}
		padding += size - len(cert.Raw)
	}
	t.Fatalf("no certificate with %d bytes", size)
	return nil
}

// The product exists for this case: addresses that disagree, one of them down.
func TestCheckKeepsAddressesApart(t *testing.T) {
	ca := newTestCA(t)
	noSubject := leafTemplate()
	noSubject.Subject = pkix.Name{}
	older, newer := ca.issue(t, leafTemplate(), ecdsaKey(t)), ca.issue(t, noSubject, ecdsaKey(t))
	// Served in the wrong order and with an unneeded root: report it as served.
	newer.Certificate = [][]byte{newer.Certificate[0], ca.root.Raw, ca.intermediate.Raw}

	network := testNetwork{
		"8.0.0.1":     serveTLS(t, &tls.Config{Certificates: []tls.Certificate{older}}),
		"8.0.0.2":     refused,
		"8.0.0.3":     serveTLS(t, &tls.Config{Certificates: []tls.Certificate{newer}}),
		"2600::1":     serveTLS(t, &tls.Config{Certificates: []tls.Certificate{newer}}),
		"192.168.0.1": serve(t, func(net.Conn) { t.Error("probe connected to a private address") }),

		ipv6References[0].Addr().String(): refused,
		ipv6References[1].Addr().String(): refused,
	}
	checker := &Checker{
		roots:  ca.roots,
		lookup: staticDNS("8.0.0.3", "2600::1", "8.0.0.1", "192.168.0.1", "8.0.0.2"),
		dial:   network.dial,
	}
	result := mustCheck(t, checker)

	sum := func(der []byte) string { return fmt.Sprintf("%x", sha256.Sum256(der)) }
	olderChain := []string{sum(older.Certificate[0]), sum(ca.intermediate.Raw)}
	newerChain := []string{sum(newer.Certificate[0]), sum(ca.root.Raw), sum(ca.intermediate.Raw)}
	want := []struct {
		ip     string
		status Status
		chain  []string
	}{
		{"8.0.0.1", StatusOK, olderChain},
		{"8.0.0.2", StatusConnectFailed, nil},
		{"8.0.0.3", StatusOK, newerChain},
		{"192.168.0.1", StatusBlocked, nil},
		{"2600::1", StatusOK, newerChain},
	}
	if len(result.Endpoints) != len(want) {
		t.Fatalf("got %d endpoints, want %d", len(result.Endpoints), len(want))
	}
	for i, w := range want {
		got := result.Endpoints[i]
		if got.IP.String() != w.ip || got.Status != w.status || !slices.Equal(got.ChainSHA256, w.chain) {
			t.Errorf("endpoint %d = %v %q %v, want %s %q %v", i, got.IP, got.Status, got.ChainSHA256, w.ip, w.status, w.chain)
		}
	}
	if len(result.Certificates) != 4 {
		t.Errorf("got %d certificates, want 4: two leaves, one intermediate, one root", len(result.Certificates))
	}
	// The values of the certificate that pki_test.go issues. They are written
	// out because deriving them here would repeat the code under test.
	leaf := result.Certificates[olderChain[0]]
	if leaf.Subject != (Name{CommonName: testHost}) ||
		leaf.Issuer != (Name{CommonName: "Test Intermediate", Organization: "Test Org", Country: "US"}) || leaf.Serial != "04f1" ||
		leaf.KeyAlgorithm != "ECDSA-P256" || leaf.SignatureAlgorithm != "ECDSA-SHA256" || !slices.Equal(leaf.Names, []string{testHost}) {
		t.Errorf("leaf summary = %+v", leaf)
	}
	if got := result.Certificates[newerChain[0]].Subject; got != (Name{}) {
		t.Errorf("subject of a certificate without one = %+v, want it empty", got)
	}
}

func TestCheckNamesAlgorithms(t *testing.T) {
	ca := newTestCA(t)
	rsaCA := newTestCA(t)
	rsaCA.key = rsaKey(t)
	rsaCA.intermediate = sign(t, caTemplate("RSA Intermediate", time.Now().Add(time.Hour)), rsaCA.root, rsaCA.key.Public(), rsaCA.rootKey)
	sha384 := leafTemplate()
	sha384.SignatureAlgorithm = x509.SHA384WithRSA
	pss := leafTemplate()
	pss.SignatureAlgorithm = x509.SHA512WithRSAPSS

	// Replace an object identifier with an unassigned one of the same length,
	// as a certificate newer than this version of Go would have.
	valid := ca.issue(t, leafTemplate(), ecdsaKey(t))
	unknown := func(from, to []byte) []byte {
		return bytes.ReplaceAll(valid.Certificate[0], from, to)
	}
	ecdsaWithSHA256 := []byte{0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x02}
	unassignedSignature := []byte{0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x63}
	ecPublicKey := []byte{0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01}
	unassignedKey := []byte{0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x63}

	tests := []struct {
		name                   string
		der                    []byte
		wantKey, wantSignature string
	}{
		{"RSA", rsaCA.issue(t, sha384, rsaKey(t)).Certificate[0], "RSA-2048", "RSA-SHA384"},
		{"RSA-PSS", rsaCA.issue(t, pss, ecdsaKey(t)).Certificate[0], "ECDSA-P256", "RSAPSS-SHA512"},
		{"unknown signature", unknown(ecdsaWithSHA256, unassignedSignature), "ECDSA-P256", "1.2.840.10045.4.3.99"},
		{"unknown key", unknown(ecPublicKey, unassignedKey), "1.2.840.10045.2.99", "ECDSA-SHA256"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Served after a valid leaf, because a handshake cannot use an
			// unknown key.
			served := valid
			served.Certificate = [][]byte{valid.Certificate[0], tt.der}
			network := testNetwork{"8.0.0.1": serveTLS(t, &tls.Config{Certificates: []tls.Certificate{served}})}
			result := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial})
			chain := result.Endpoints[0].ChainSHA256
			if len(chain) != 2 {
				t.Fatalf("got %d certificates (%s), want 2", len(chain), outcome(result.Endpoints[0]))
			}
			got := result.Certificates[chain[1]]
			if got.KeyAlgorithm != tt.wantKey || got.SignatureAlgorithm != tt.wantSignature {
				t.Errorf("key, signature algorithm = %s, %s, want %s, %s", got.KeyAlgorithm, got.SignatureAlgorithm, tt.wantKey, tt.wantSignature)
			}
		})
	}
}

func TestCheckAcceptsLongestRequestID(t *testing.T) {
	id := strings.Repeat("r", 128)
	checker := &Checker{lookup: staticDNS()}
	result, err := checker.Check(t.Context(), Request{Hostname: testHost, Port: 443, Protocol: "tls", RequestID: id})
	if err != nil || result.RequestID != id {
		t.Errorf("Check with a request ID of 128 bytes = %+v, %v, want it returned", result, err)
	}
}

func TestCheckRejectsRequest(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		want error
	}{
		{"port outside the allowlist", Request{Hostname: testHost, Port: 22, Protocol: "tls"}, ErrPortNotAllowed},
		{"plain HTTP port", Request{Hostname: testHost, Port: 80, Protocol: "tls"}, ErrPortNotAllowed},
		{"unknown protocol", Request{Hostname: testHost, Port: 443, Protocol: "smtp"}, ErrInvalidRequest},
		{"long request ID", Request{Hostname: testHost, Port: 443, Protocol: "tls", RequestID: strings.Repeat("r", 129)}, ErrInvalidRequest},
		{"IP address", Request{Hostname: "8.8.8.8", Port: 443, Protocol: "tls"}, ErrInvalidHostname},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Without a resolver, a request that is not rejected first panics.
			if _, err := new(Checker).Check(t.Context(), tt.req); !errors.Is(err, tt.want) {
				t.Errorf("Check(%+v) error = %v, want %v", tt.req, err, tt.want)
			}
		})
	}
}

// Before TLS 1.3, a server refuses a client without a certificate by ending the
// handshake. The certificate was read, so that is ok. Any other end is not.
func TestCheckTellsRefusalFromFailure(t *testing.T) {
	ca := newTestCA(t)
	cert := ca.issue(t, leafTemplate(), ecdsaKey(t))
	alert := func(number byte) func(*net.TCPConn) {
		return func(c *net.TCPConn) { c.Write([]byte{21, 3, 3, 0, 2, 2, number}) }
	}
	tests := []struct {
		name string
		end  func(*net.TCPConn)
		want string
	}{
		{"close", func(c *net.TCPConn) { c.CloseWrite() }, "ok"},
		{"reset", func(c *net.TCPConn) { c.SetLinger(0); c.Close() }, "ok"},
		{"handshake_failure", alert(40), "ok"},
		{"bad_certificate", alert(42), "ok"},
		{"unsupported_certificate", alert(43), "ok"},
		{"certificate_unknown", alert(46), "ok"},
		{"unknown_ca", alert(48), "ok"},
		{"access_denied", alert(49), "ok"},
		{"certificate_required", alert(116), "ok"},

		{"bad_record_mac", alert(20), "tls_failed alert_bad_record_mac"},
		{"decrypt_error", alert(51), "tls_failed alert_error_decrypting_message"},
		{"internal_error", alert(80), "tls_failed alert_internal_error"},
		{"unexpected message", func(c *net.TCPConn) { c.Write([]byte{22, 3, 3, 0, 4, 14, 0, 0, 0}) }, "tls_failed handshake_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := serve(t, func(conn net.Conn) {
				config := &tls.Config{
					Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequestClientCert, MaxVersion: tls.VersionTLS12,
					// Runs once the client has answered the request.
					VerifyConnection: func(tls.ConnectionState) error {
						tt.end(conn.(*net.TCPConn))
						io.Copy(io.Discard, conn) // until the probe closes
						return errors.New("ended by the test")
					},
				}
				tls.Server(conn, config).Handshake()
			})
			network := testNetwork{"8.0.0.1": server}
			got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
			if outcome(got) != tt.want || got.LeafSHA256 == "" {
				t.Errorf("endpoint = %q with leaf %q, want %q with a leaf", outcome(got), got.LeafSHA256, tt.want)
			}
		})
	}
}

func TestConnectFailure(t *testing.T) {
	tests := []struct {
		err        error // as the dialer returns it: the failed system call matters
		wantStatus Status
		wantReason string
	}{
		{os.NewSyscallError("connect", syscall.ECONNRESET), StatusConnectFailed, "connection_reset"},
		{os.NewSyscallError("connect", syscall.EHOSTUNREACH), StatusConnectFailed, "unreachable"},
		{os.NewSyscallError("connect", syscall.ENETUNREACH), StatusConnectFailed, "unreachable"},
		{os.NewSyscallError("connect", syscall.EACCES), StatusConnectFailed, "unreachable"}, // ICMPv6 "administratively prohibited"
		{os.NewSyscallError("connect", syscall.ETIMEDOUT), StatusTimeout, "connect_timeout"},
		// A fault of the probe must not be blamed on the site.
		{os.NewSyscallError("socket", syscall.EMFILE), StatusNotTested, "probe_error"},
		{os.NewSyscallError("connect", syscall.ENOBUFS), StatusNotTested, "probe_error"},
		{os.NewSyscallError("connect", syscall.ENOMEM), StatusNotTested, "probe_error"},
		{os.NewSyscallError("connect", syscall.EPERM), StatusNotTested, "probe_error"},
		{os.NewSyscallError("connect", syscall.EADDRNOTAVAIL), StatusNotTested, "probe_error"},
		{errors.New("not from the network"), StatusNotTested, "probe_error"},
	}
	for _, tt := range tests {
		dial := func(context.Context, netip.AddrPort) (net.Conn, error) {
			return nil, &net.OpError{Op: "dial", Err: tt.err}
		}
		got := mustCheck(t, &Checker{lookup: staticDNS("8.0.0.1"), dial: dial}).Endpoints[0]
		if got.Status != tt.wantStatus || got.Reason != tt.wantReason {
			t.Errorf("%v: status = %q (%s), want %q (%s)", tt.err, got.Status, got.Reason, tt.wantStatus, tt.wantReason)
		}
	}
}

func TestRootConstraintsApply(t *testing.T) {
	ca := newTestCA(t)
	distrusted := func(yield func(bundle.Root) bool) {
		yield(bundle.Root{
			Certificate: ca.root.Raw,
			Constraint:  func([]*x509.Certificate) error { return errors.New("issued after the distrust date") },
		})
	}
	roots, err := rootPool(distrusted)
	if err != nil {
		t.Fatal(err)
	}
	network := testNetwork{"8.0.0.1": serveTLS(t, &tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))},
	})}
	got := mustCheck(t, &Checker{roots: roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
	if got.Validation.Trusted {
		t.Error("trusted = true for a chain that the root's constraint rejects, want false")
	}
}

type countedConn struct {
	net.Conn
	open *atomic.Int32
	once sync.Once
}

func (c *countedConn) Close() error {
	c.once.Do(func() { c.open.Add(-1) })
	return c.Conn.Close()
}

func TestCheckClosesConnections(t *testing.T) {
	ca := newTestCA(t)
	network := testNetwork{
		"8.0.0.1": serveTLS(t, &tls.Config{Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))}}),
		"8.0.0.2": serve(t, func(c net.Conn) { io.WriteString(c, "not TLS\r\n"); io.Copy(io.Discard, c) }),
	}
	var opened, open atomic.Int32
	dial := func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
		conn, err := network.dial(ctx, addr)
		if err != nil {
			return nil, err
		}
		opened.Add(1)
		open.Add(1)
		return &countedConn{Conn: conn, open: &open}, nil
	}
	mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1", "8.0.0.2"), dial: dial})
	if opened.Load() != 2 || open.Load() != 0 {
		t.Errorf("%d connections opened, %d still open, want 2 and 0", opened.Load(), open.Load())
	}
}

// Guards against a module update that leaves the roots empty or undated.
func TestNewLoadsRoots(t *testing.T) {
	roots, err := mozillaRoots()
	if err != nil {
		t.Fatal(err)
	}
	if roots.Equal(x509.NewCertPool()) {
		t.Error("no trusted roots")
	}
	if date, err := rootBundleDate(); err != nil {
		t.Errorf("rootBundleDate() = %q, %v", date, err)
	}
}
