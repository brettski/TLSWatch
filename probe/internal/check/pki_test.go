// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"
)

const testHost = "www.tlswatch-test.com"

// testCA is a root with one intermediate that issues the leaves.
type testCA struct {
	roots        *x509.CertPool
	root         *x509.Certificate
	rootKey      crypto.Signer
	intermediate *x509.Certificate
	key          crypto.Signer
}

func newTestCA(t *testing.T) *testCA {
	t.Helper()
	now := time.Now()
	ca := &testCA{roots: x509.NewCertPool(), rootKey: ecdsaKey(t)}
	ca.root = sign(t, caTemplate("Test Root", now.Add(24*time.Hour)), nil, ca.rootKey.Public(), ca.rootKey)
	ca.roots.AddCert(ca.root)
	ca.reissueIntermediate(t, now.Add(24*time.Hour))
	return ca
}

func (ca *testCA) reissueIntermediate(t *testing.T, notAfter time.Time) {
	t.Helper()
	ca.key = ecdsaKey(t)
	ca.intermediate = sign(t, caTemplate("Test Intermediate", notAfter), ca.root, ca.key.Public(), ca.rootKey)
}

func caTemplate(name string, notAfter time.Time) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name, Organization: []string{"Test Org"}, Country: []string{"US"}},
		NotBefore:             time.Now().Add(-1000 * time.Hour),
		NotAfter:              notAfter,
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
}

func leafTemplate() *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: big.NewInt(0x04f1),
		Subject:      pkix.Name{CommonName: testHost},
		DNSNames:     []string{testHost},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
}

// issue returns a leaf for key, served with the intermediate.
func (ca *testCA) issue(t *testing.T, template *x509.Certificate, key crypto.Signer) tls.Certificate {
	t.Helper()
	leaf := sign(t, template, ca.intermediate, key.Public(), ca.key)
	return tls.Certificate{Certificate: [][]byte{leaf.Raw, ca.intermediate.Raw}, PrivateKey: key}
}

// sign creates a certificate, self-signed if parent is nil.
func sign(t *testing.T, template, parent *x509.Certificate, pub crypto.PublicKey, signer crypto.Signer) *x509.Certificate {
	t.Helper()
	if parent == nil {
		parent = template
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, pub, signer)
	if err != nil {
		t.Fatalf("creating certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parsing certificate: %v", err)
	}
	return cert
}

func ecdsaKey(t testing.TB) crypto.Signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func rsaKey(t testing.TB) crypto.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}
