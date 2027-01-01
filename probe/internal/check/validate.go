// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto/x509"
	"time"
)

// Validation holds three independent conclusions about a served chain.
type Validation struct {
	Trusted   bool `json:"trusted"`
	NameMatch bool `json:"name_match"`
	InDate    bool `json:"in_date"`
}

// validate checks a chain as served, leaf first, at the time now.
func validate(chain []*x509.Certificate, host string, roots *x509.CertPool, now time.Time) Validation {
	leaf := chain[0]
	return Validation{
		Trusted:   trusted(chain, roots, now),
		NameMatch: leaf.VerifyHostname(host) == nil,
		InDate:    inDate(leaf, now),
	}
}

func inDate(cert *x509.Certificate, now time.Time) bool {
	return !now.Before(cert.NotBefore) && !now.After(cert.NotAfter)
}

func trusted(chain []*x509.Certificate, roots *x509.CertPool, now time.Time) bool {
	intermediates := x509.NewCertPool()
	for _, cert := range chain[1:] {
		intermediates.AddCert(cert)
	}
	// An expired leaf can still come from a trusted issuer. Verify a copy that
	// is valid now, so that InDate alone reports the leaf's dates. All other
	// certificates must be valid now. The signature covers the original bytes.
	leaf := *chain[0]
	if now.After(leaf.NotAfter) {
		leaf.NotAfter = now
	}
	if now.Before(leaf.NotBefore) {
		leaf.NotBefore = now
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		CurrentTime:   now,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return err == nil
}
