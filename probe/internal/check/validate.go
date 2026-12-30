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
		InDate:    !now.Before(leaf.NotBefore) && !now.After(leaf.NotAfter),
	}
}

func trusted(chain []*x509.Certificate, roots *x509.CertPool, now time.Time) bool {
	leaf := chain[0]
	intermediates := x509.NewCertPool()
	for _, cert := range chain[1:] {
		intermediates.AddCert(cert)
	}
	// An expired leaf can still come from a trusted issuer. Verify it at the
	// nearest moment it was valid, so that InDate alone reports the dates. An
	// expired intermediate still breaks trust.
	at := now
	if at.After(leaf.NotAfter) {
		at = leaf.NotAfter
	}
	if at.Before(leaf.NotBefore) {
		at = leaf.NotBefore
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		CurrentTime:   at,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return err == nil
}
