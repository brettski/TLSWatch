// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

// A server chooses what it sends, so these limits keep the result small enough
// to store. The whole result stays under maxResultBytes as compact JSON.
const (
	maxResultBytes = 256 << 10
	// maxCertificatesBytes leaves the rest for the endpoints and the DNS path,
	// which have fixed limits of their own.
	maxCertificatesBytes = 128 << 10
	maxListedChain       = 10
	maxListedNames       = 100
	maxTextRunes         = 256
)

// newResult evaluates what the attempts found. It fails if a fault of the probe
// prevents the findings. started keeps its monotonic clock, which measures the
// duration.
func (c *Checker) newResult(req Request, host string, started, now time.Time, dns DNS, found []described) (*Result, error) {
	endpoints := make([]Endpoint, len(found))
	chains := make([][]Certificate, len(found))
	observations := make([]observation, len(found))
	for i, d := range found {
		endpoints[i], chains[i], observations[i] = d.endpoint, d.chain, d.observation
	}
	certificates, omitted := collectCertificates(endpoints, chains)
	findings, err := evaluate(host, dns, observations, now)
	if err != nil {
		return nil, fmt.Errorf("evaluating the findings for %s: %w", host, err)
	}
	return &Result{
		SchemaVersion:       schemaVersion,
		RequestID:           req.RequestID,
		Target:              Target{Hostname: host, Port: req.Port, Protocol: req.Protocol},
		Vantage:             c.vantage,
		StartedAt:           now,
		DurationMS:          time.Since(started).Milliseconds(),
		DNS:                 dns,
		Endpoints:           endpoints,
		Certificates:        certificates,
		CertificatesOmitted: omitted,
		RulesetVersion:      rulesetVersion,
		Findings:            findings,
	}, nil
}

// described is an observation with the certificates that its chain lists. It
// holds no certificate as served.
type described struct {
	observation
	chain   []Certificate
	reached bool // see attempt
	busy    bool // see attempt
}

func withoutCertificate(ip netip.Addr, status Status, reason string) described {
	return described{observation: observation{endpoint: Endpoint{IP: ip, Status: status, Reason: reason}}}
}

// describe turns the outcome for one address into its part of the result.
func (c *Checker) describe(host string, ip netip.Addr, a attempt, now time.Time) described {
	failed := withoutCertificate(ip, StatusNotTested, "probe_error")
	failed.reached = a.reached
	return orOnPanic(failed, func() described {
		d := withoutCertificate(ip, a.status, a.reason)
		d.reached, d.busy = a.reached, a.busy
		if a.session == nil {
			return d
		}
		d.endpoint.addSession(a.session)
		// The whole chain counts here, not only the part that is listed.
		validation := validate(a.session.chain, host, c.roots, now)
		d.endpoint.Validation = &validation
		d.leaf = newLeafFacts(a.session.chain, validation, now)
		for _, cert := range a.session.chain[:len(d.endpoint.ChainSHA256)] {
			d.chain = append(d.chain, summarize(cert, host))
		}
		return d
	}, "host", host, "ip", ip)
}

func (e *Endpoint) addSession(s *session) {
	listed := s.chain[:min(len(s.chain), maxListedChain)]
	e.ChainOmitted = len(s.chain) - len(listed)
	for _, cert := range listed {
		e.ChainSHA256 = append(e.ChainSHA256, fingerprint(cert))
	}
	e.LeafSHA256 = e.ChainSHA256[0]
	e.TLSVersion = strings.TrimPrefix(tls.VersionName(s.version), "TLS ")
	e.Cipher = tls.CipherSuiteName(s.cipher)
	switch {
	case s.keyExchange != 0:
		e.KeyExchange = strings.TrimPrefix(s.keyExchange.String(), "Curve")
	case strings.HasPrefix(e.Cipher, "TLS_RSA_"):
		e.KeyExchange = "RSA"
	}
	e.HandshakeMS = new(s.duration.Milliseconds())
}

// collectCertificates lists each certificate once, up to maxCertificatesBytes,
// and counts the ones left out. Leaves go first, because the findings and the
// page depend on them.
func collectCertificates(endpoints []Endpoint, chains [][]Certificate) (certificates map[string]Certificate, omitted int) {
	certificates = map[string]Certificate{}
	seen := map[string]bool{}
	var size int
	for position := range maxListedChain {
		for i, chain := range chains {
			if position >= len(chain) {
				continue
			}
			sum := endpoints[i].ChainSHA256[position]
			if seen[sum] {
				continue
			}
			seen[sum] = true
			entry, err := json.Marshal(map[string]Certificate{sum: chain[position]})
			if err != nil || size+len(entry) > maxCertificatesBytes {
				omitted++
				continue
			}
			size += len(entry)
			certificates[sum] = chain[position]
		}
	}
	return certificates, omitted
}
