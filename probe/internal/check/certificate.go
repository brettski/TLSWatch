// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Certificate summarizes one served certificate. Its text fields are chosen by
// whoever issued the certificate and are untrusted.
type Certificate struct {
	Subject            Name      `json:"subject"`
	Issuer             Name      `json:"issuer"`
	Serial             string    `json:"serial"`
	SignatureAlgorithm string    `json:"signature_algorithm"`
	Names              []string  `json:"names"`
	NamesOmitted       int       `json:"names_omitted,omitempty"`
	KeyAlgorithm       string    `json:"key_algorithm"`
	NotBefore          time.Time `json:"not_before"`
	NotAfter           time.Time `json:"not_after"`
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

func summarize(cert *x509.Certificate, host string) Certificate {
	total := len(cert.DNSNames) + len(cert.IPAddresses)
	names := []string{}
	for _, name := range closestNames(cert.DNSNames, host)[:min(len(cert.DNSNames), maxListedNames)] {
		names = append(names, clip(name))
	}
	for _, ip := range cert.IPAddresses[:min(len(cert.IPAddresses), maxListedNames-len(names))] {
		names = append(names, ip.String())
	}
	return Certificate{
		Subject:            newName(cert.Subject),
		Issuer:             newName(cert.Issuer),
		Serial:             clip(hex.EncodeToString(cert.SerialNumber.Bytes())),
		Names:              names,
		NamesOmitted:       total - len(names),
		KeyAlgorithm:       clip(keyAlgorithm(cert)),
		SignatureAlgorithm: clip(signatureAlgorithm(cert)),
		NotBefore:          resultTime(cert.NotBefore),
		NotAfter:           resultTime(cert.NotAfter),
	}
}

// closestNames sorts names by how close they are to host: first those that
// cover it, then those with the most labels equal to its own, counted from the
// last. Equally close names keep their order.
func closestNames(names []string, host string) []string {
	hostLabels := strings.Split(host, ".")
	closeness := make(map[string]int, len(names))
	// Reused, because a hostile certificate can hold 20,000 names.
	single := &x509.Certificate{DNSNames: make([]string, 1)}
	for _, name := range names {
		// The rule for one name must be the rule for the whole certificate.
		single.DNSNames[0] = name
		if single.VerifyHostname(host) == nil {
			closeness[name] = len(hostLabels) + 1
			continue
		}
		labels := strings.Split(name, ".")
		var equal int
		for equal < min(len(labels), len(hostLabels)) &&
			strings.EqualFold(labels[len(labels)-1-equal], hostLabels[len(hostLabels)-1-equal]) {
			equal++
		}
		closeness[name] = equal
	}
	return slices.SortedStableFunc(slices.Values(names), func(a, b string) int {
		return cmp.Compare(closeness[b], closeness[a])
	})
}

// resultTime returns t in UTC, moved to the nearest year that JSON can hold. The
// time zone in a certificate can push a date outside the years 0 to 9999, and
// one such date would make the whole result impossible to encode.
func resultTime(t time.Time) time.Time {
	t = t.UTC()
	switch {
	case t.Year() < 0:
		return time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	case t.Year() > 9999:
		return time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	}
	return t
}

// clip shortens text to maxTextRunes. The last character is then an ellipsis,
// so that a reader can see the cut.
func clip(text string) string {
	var count int
	for i := range text {
		if count == maxTextRunes-1 {
			if _, size := utf8.DecodeRuneInString(text[i:]); i+size < len(text) {
				return text[:i] + "…"
			}
		}
		count++
	}
	return text
}

// newName joins repeated parts, which are rare, so that none is lost.
func newName(name pkix.Name) Name {
	return Name{
		CommonName:   clip(name.CommonName),
		Organization: clip(strings.Join(name.Organization, ", ")),
		Country:      clip(strings.Join(name.Country, ", ")),
	}
}

// keyAlgorithm names the type and size of the key in cert. A type unknown to
// crypto/x509 is given as its object identifier.
func keyAlgorithm(cert *x509.Certificate) string {
	switch key := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA-%d", key.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA-" + strings.ReplaceAll(key.Curve.Params().Name, "-", "")
	}
	if cert.PublicKeyAlgorithm != x509.UnknownPublicKeyAlgorithm {
		return cert.PublicKeyAlgorithm.String()
	}
	var info struct {
		Algorithm pkix.AlgorithmIdentifier
		Key       asn1.BitString
	}
	if _, err := asn1.Unmarshal(cert.RawSubjectPublicKeyInfo, &info); err != nil {
		return "unknown"
	}
	return info.Algorithm.Algorithm.String()
}

// signatureAlgorithm names how the issuer signed cert, key type first. An
// algorithm unknown to crypto/x509 is given as its object identifier.
func signatureAlgorithm(cert *x509.Certificate) string {
	if cert.SignatureAlgorithm != x509.UnknownSignatureAlgorithm {
		name := cert.SignatureAlgorithm.String()
		// crypto/x509 writes ECDSA-SHA256 but SHA256-RSA.
		if hash, key, ok := strings.Cut(name, "-"); ok && strings.HasPrefix(key, "RSA") {
			return key + "-" + hash
		}
		return name
	}
	var signed struct {
		Certificate asn1.RawValue
		Algorithm   pkix.AlgorithmIdentifier
		Signature   asn1.BitString
	}
	if _, err := asn1.Unmarshal(cert.Raw, &signed); err != nil {
		return "unknown"
	}
	return signed.Algorithm.Algorithm.String()
}
