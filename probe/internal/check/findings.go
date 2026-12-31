// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"bytes"
	"cmp"
	"crypto/x509"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// rulesetVersion changes whenever the same observations would give other
// findings.
const rulesetVersion = "1"

// A certificate expires soon if both less than a fifth of its lifetime and
// less than expiringSoonLimit is left.
const (
	expiringSoonShare = 5
	expiringSoonLimit = 30 * 24 * time.Hour
)

// Severity says how serious a finding is.
type Severity string

const (
	SeverityCritical    Severity = "critical"
	SeverityWarning     Severity = "warning"
	SeverityInformation Severity = "information"
)

// Finding is one conclusion about the observations in a [Result]. The codes and
// causes are the rows of docs/outcomes.md, which also holds their wording.
type Finding struct {
	Code     string       `json:"code"`
	Severity Severity     `json:"severity"`
	Cause    string       `json:"cause,omitempty"`
	IPs      []netip.Addr `json:"ips"`
	// LeafSHA256 is set if the finding is about one certificate.
	LeafSHA256          string               `json:"leaf_sha256,omitempty"`
	NewerLeafSHA256     string               `json:"newer_leaf_sha256,omitempty"`
	ExpiredIntermediate *ExpiredIntermediate `json:"expired_intermediate,omitempty"`
}

// ExpiredIntermediate describes the certificate that broke a chain. It is
// repeated here because the result may leave that certificate out.
type ExpiredIntermediate struct {
	Subject  Name      `json:"subject"` // without the country
	NotAfter time.Time `json:"not_after"`
}

// Causes of chain_untrusted.
const (
	causeSelfSigned          = "self_signed"
	causeIncomplete          = "incomplete"
	causeLikelyIncomplete    = "likely_incomplete"
	causeExpiredIntermediate = "expired_intermediate"
	causeOther               = "other"
)

// Causes of endpoint_failed and all_endpoints_failed.
const (
	causeNoAnswer               = "no_answer"
	causeRefused                = "refused"
	causeNotTLS                 = "not_tls"
	causeUnreadable             = "certificate_unreadable"
	causeFailedAfterCertificate = "failed_after_certificate"
	causeUnknown                = "unknown"
	causeHandshakeFailed        = "handshake_failed"
)

// The order in which findings are listed, from docs/outcomes.md. The DNS codes
// that are missing here are always the only finding.
var (
	findingCodes = []string{
		"all_endpoints_failed",
		"cert_expired", "cert_not_yet_valid", "name_mismatch", "chain_untrusted",
		"older_cert_served", "cert_expiring_soon",
		"endpoint_failed", "endpoint_blocked", "dns_partial", "leaf_differs",
	}
	findingCauses = []string{
		causeSelfSigned, causeIncomplete, causeLikelyIncomplete, causeExpiredIntermediate, causeOther,
		causeNoAnswer, causeRefused, causeNotTLS, causeUnreadable,
		causeFailedAfterCertificate, causeUnknown, causeHandshakeFailed,
	}
)

// leafFacts is what the findings need from a served chain. It is read from the
// full certificates, because the result shortens them.
type leafFacts struct {
	sha256              string
	key                 x509.PublicKeyAlgorithm
	notBefore, notAfter time.Time
	validation          Validation
	// untrustedCause is empty for a trusted chain. It is never
	// causeIncomplete, which takes a second address to tell.
	untrustedCause      string
	expiredIntermediate *ExpiredIntermediate
}

func newLeafFacts(chain []*x509.Certificate, validation Validation, now time.Time) *leafFacts {
	leaf := chain[0]
	facts := &leafFacts{
		sha256:     fingerprint(leaf),
		key:        leaf.PublicKeyAlgorithm,
		notBefore:  leaf.NotBefore,
		notAfter:   leaf.NotAfter,
		validation: validation,
	}
	if !validation.Trusted {
		facts.untrustedCause, facts.expiredIntermediate = untrustedCause(chain, now)
	}
	return facts
}

func (l *leafFacts) valid() bool {
	return l.validation == Validation{Trusted: true, NameMatch: true, InDate: true}
}

func (l *leafFacts) expiresSoon(now time.Time) bool {
	left := l.notAfter.Sub(now)
	return l.validation.InDate && left < expiringSoonLimit &&
		left*expiringSoonShare < l.notAfter.Sub(l.notBefore)
}

// untrustedCause says why a chain, leaf first, is not trusted.
func untrustedCause(chain []*x509.Certificate, now time.Time) (string, *ExpiredIntermediate) {
	leaf := chain[0]
	if selfIssued(leaf) {
		return causeSelfSigned, nil
	}
	// A leaf that is sent twice is still only the leaf.
	if !slices.ContainsFunc(chain, func(c *x509.Certificate) bool { return !c.Equal(leaf) }) {
		return causeLikelyIncomplete, nil
	}
	if cert := findExpiredIntermediate(chain, now); cert != nil {
		subject := newName(cert.Subject)
		subject.Country = ""
		return causeExpiredIntermediate, &ExpiredIntermediate{Subject: subject, NotAfter: resultTime(cert.NotAfter)}
	}
	return causeOther, nil
}

func selfIssued(cert *x509.Certificate) bool {
	return bytes.Equal(cert.RawSubject, cert.RawIssuer)
}

// findExpiredIntermediate follows the issuers from the leaf and returns the
// first expired certificate that no other served certificate replaces, or nil.
// An expired certificate that the leaf does not lead to broke nothing.
func findExpiredIntermediate(chain []*x509.Certificate, now time.Time) *x509.Certificate {
	visited := make([]bool, len(chain))
	visited[0] = true
	path := []*x509.Certificate{chain[0]}
	for i := 0; i < len(path); i++ {
		var issuers []int
		var replaced bool
		for j, cert := range chain {
			if bytes.Equal(cert.RawSubject, path[i].RawIssuer) {
				issuers = append(issuers, j)
				replaced = replaced || inDate(cert, now)
			}
		}
		for _, j := range issuers {
			cert := chain[j]
			if now.After(cert.NotAfter) {
				if replaced {
					continue
				}
				if !selfIssued(cert) {
					return cert
				}
			}
			if !visited[j] {
				visited[j] = true
				path = append(path, cert)
			}
		}
	}
	return nil
}

// observation is one address as the findings see it.
type observation struct {
	endpoint Endpoint
	leaf     *leafFacts // nil if no certificate was read
}

// evaluate returns the findings, worst first, in the order of docs/outcomes.md.
// A fault is an error, because a result without its findings would claim that
// nothing is wrong.
func evaluate(host string, dns DNS, observations []observation, now time.Time) ([]Finding, error) {
	findings := orOnPanic(nil, func() []Finding { return allFindings(dns, observations, now) }, "host", host)
	if findings == nil {
		return nil, errors.New("internal fault")
	}
	return findings, nil
}

func allFindings(dns DNS, observations []observation, now time.Time) []Finding {
	switch dns.Status {
	case DNSNameNotFound:
		return []Finding{{Code: "dns_name_not_found", Severity: SeverityCritical, IPs: []netip.Addr{}}}
	case DNSNoAddresses:
		return []Finding{{Code: "dns_no_addresses", Severity: SeverityCritical, IPs: []netip.Addr{}}}
	case DNSLookupFailed:
		return []Finding{{Code: "dns_lookup_failed", Severity: SeverityWarning, IPs: []netip.Addr{}}}
	}

	findings := []Finding{}
	for _, o := range observations {
		for _, f := range addressFindings(o, observations, now) {
			i := slices.IndexFunc(findings, f.sameProblem)
			if i < 0 {
				i = len(findings)
				findings = append(findings, f)
			}
			findings[i].IPs = append(findings[i].IPs, o.endpoint.IP)
		}
	}
	if dns.Status == DNSPartial {
		findings = append(findings, Finding{Code: "dns_partial", Severity: SeverityWarning, IPs: []netip.Addr{}})
	}
	if ips := differingAddresses(observations); len(ips) > 0 {
		findings = append(findings, Finding{Code: "leaf_differs", Severity: SeverityInformation, IPs: ips})
	}
	slices.SortStableFunc(findings, compareFindings)
	return findings
}

// addressFindings returns the findings for one address, without its IP. The
// conditions are separate, so several can apply.
func addressFindings(o observation, all []observation, now time.Time) []Finding {
	var findings []Finding
	switch o.endpoint.Status {
	case StatusOK:
	case StatusNotTested:
		return nil // even if its certificate was read
	case StatusBlocked:
		return []Finding{{Code: "endpoint_blocked", Severity: SeverityWarning}}
	default:
		f := Finding{Code: "all_endpoints_failed", Severity: SeverityCritical, Cause: failureCause(o.endpoint)}
		if slices.ContainsFunc(all, func(other observation) bool { return other.endpoint.Status == StatusOK }) {
			f.Code, f.Severity = "endpoint_failed", SeverityWarning
		}
		findings = append(findings, f)
	}
	leaf := o.leaf
	if leaf == nil {
		return findings
	}

	if now.After(leaf.notAfter) {
		f := Finding{Code: "cert_expired", Severity: SeverityCritical, LeafSHA256: leaf.sha256}
		if newer := newestValid(all, func(l *leafFacts) bool { return l.notBefore.After(leaf.notBefore) }); newer != nil {
			f.NewerLeafSHA256 = newer.sha256
		}
		findings = append(findings, f)
	}
	if now.Before(leaf.notBefore) {
		findings = append(findings, Finding{Code: "cert_not_yet_valid", Severity: SeverityCritical, LeafSHA256: leaf.sha256})
	}
	if !leaf.validation.NameMatch {
		findings = append(findings, Finding{Code: "name_mismatch", Severity: SeverityCritical, LeafSHA256: leaf.sha256})
	}
	if !leaf.validation.Trusted {
		f := Finding{
			Code: "chain_untrusted", Severity: SeverityCritical, Cause: leaf.untrustedCause,
			LeafSHA256: leaf.sha256, ExpiredIntermediate: leaf.expiredIntermediate,
		}
		if f.Cause == causeLikelyIncomplete && slices.ContainsFunc(all, func(other observation) bool {
			return other.endpoint.Status == StatusOK && other.leaf.sha256 == leaf.sha256 && other.leaf.validation.Trusted
		}) {
			f.Cause = causeIncomplete
		}
		findings = append(findings, f)
	}
	if newer := replacement(o, all); newer != nil {
		findings = append(findings, Finding{
			Code: "older_cert_served", Severity: SeverityWarning, LeafSHA256: leaf.sha256, NewerLeafSHA256: newer.sha256,
		})
	}
	if leaf.expiresSoon(now) {
		findings = append(findings, Finding{Code: "cert_expiring_soon", Severity: SeverityWarning, LeafSHA256: leaf.sha256})
	}
	return findings
}

// replacement returns the newest valid leaf that o should serve in place of its
// own, or nil. Hosts often serve an RSA and an ECDSA certificate side by side,
// so only one with the same type of key counts. An expired certificate or one
// for another name has a more serious finding of its own.
func replacement(o observation, all []observation) *leafFacts {
	if o.endpoint.Status != StatusOK || !o.leaf.validation.InDate || !o.leaf.validation.NameMatch {
		return nil
	}
	return newestValid(all, func(l *leafFacts) bool {
		return l.key == o.leaf.key && l.notBefore.After(o.leaf.notBefore)
	})
}

// newestValid returns the valid leaf that starts last among those that match,
// or nil. An address whose handshake failed has not shown that its certificate
// works, so it does not count.
func newestValid(observations []observation, match func(*leafFacts) bool) *leafFacts {
	var newest *leafFacts
	for _, o := range observations {
		if o.endpoint.Status != StatusOK || !o.leaf.valid() || !match(o.leaf) {
			continue
		}
		if newest == nil || o.leaf.notBefore.After(newest.notBefore) {
			newest = o.leaf
		}
	}
	return newest
}

// differingAddresses returns the addresses that serve valid leaves, leaving out
// the older ones, or nil if these leaves are all the same.
func differingAddresses(observations []observation) []netip.Addr {
	var ips []netip.Addr
	leaves := map[string]bool{}
	for _, o := range observations {
		if o.endpoint.Status == StatusOK && o.leaf.valid() && replacement(o, observations) == nil {
			ips = append(ips, o.endpoint.IP)
			leaves[o.leaf.sha256] = true
		}
	}
	if len(leaves) < 2 {
		return nil
	}
	return ips
}

func failureCause(e Endpoint) string {
	hasCert := e.LeafSHA256 != ""
	switch e.Reason {
	case "connect_timeout", "unreachable":
		return causeNoAnswer
	case "connection_refused", "connection_reset":
		return causeRefused
	case "not_tls":
		return causeNotTLS
	case "certificate_unreadable", "chain_too_large":
		return causeUnreadable
	case "handshake_error":
		if hasCert {
			return causeFailedAfterCertificate
		}
		return causeUnknown
	}
	if hasCert && strings.HasPrefix(e.Reason, "alert_") {
		return causeFailedAfterCertificate
	}
	return causeHandshakeFailed // handshake_timeout, connection_closed or an alert
}

// sameProblem reports whether f and other differ at most in their addresses.
func (f Finding) sameProblem(other Finding) bool {
	sameIntermediate := f.ExpiredIntermediate == other.ExpiredIntermediate ||
		f.ExpiredIntermediate != nil && other.ExpiredIntermediate != nil && *f.ExpiredIntermediate == *other.ExpiredIntermediate
	return f.Code == other.Code && f.Cause == other.Cause && f.LeafSHA256 == other.LeafSHA256 &&
		f.NewerLeafSHA256 == other.NewerLeafSHA256 && sameIntermediate
}

func compareFindings(a, b Finding) int {
	return cmp.Or(
		cmp.Compare(slices.Index(findingCodes, a.Code), slices.Index(findingCodes, b.Code)),
		cmp.Compare(slices.Index(findingCauses, a.Cause), slices.Index(findingCauses, b.Cause)),
		// An expired certificate that was replaced elsewhere comes second.
		cmp.Compare(min(len(a.NewerLeafSHA256), 1), min(len(b.NewerLeafSHA256), 1)),
	)
}
