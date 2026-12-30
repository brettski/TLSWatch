// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Certificate summarizes one served certificate. Its text fields are chosen by
// whoever issued the certificate and are untrusted.
type Certificate struct {
	Subject      Name      `json:"subject"`
	Issuer       Name      `json:"issuer"`
	Serial       string    `json:"serial"`
	Names        []string  `json:"names"`
	KeyAlgorithm string    `json:"key_algorithm"`
	NotBefore    time.Time `json:"not_before"`
	NotAfter     time.Time `json:"not_after"`
}

// Name holds the parts of a certificate name that identify its holder. A part
// that the certificate leaves out is empty, and so is the whole subject of some
// domain-validated certificates.
type Name struct {
	CommonName   string `json:"common_name,omitempty"`
	Organization string `json:"organization,omitempty"`
	Country      string `json:"country,omitempty"`
}

func fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

func summarize(cert *x509.Certificate) Certificate {
	names := append([]string{}, cert.DNSNames...)
	for _, ip := range cert.IPAddresses {
		names = append(names, ip.String())
	}
	return Certificate{
		Subject:      newName(cert.Subject),
		Issuer:       newName(cert.Issuer),
		Serial:       hex.EncodeToString(cert.SerialNumber.Bytes()),
		Names:        names,
		KeyAlgorithm: keyAlgorithm(cert),
		NotBefore:    cert.NotBefore.UTC(),
		NotAfter:     cert.NotAfter.UTC(),
	}
}

// newName joins repeated parts, which are rare, so that none is lost.
func newName(name pkix.Name) Name {
	return Name{
		CommonName:   name.CommonName,
		Organization: strings.Join(name.Organization, ", "),
		Country:      strings.Join(name.Country, ", "),
	}
}

func keyAlgorithm(cert *x509.Certificate) string {
	switch key := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA-%d", key.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA-" + strings.ReplaceAll(key.Curve.Params().Name, "-", "")
	default:
		return cert.PublicKeyAlgorithm.String()
	}
}
