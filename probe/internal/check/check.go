// SPDX-License-Identifier: AGPL-3.0-only

// Package check reads the TLS certificate served by every address behind a
// hostname. The behavior is specified in docs/spec.md.
package check

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"
)

const (
	schemaVersion = "1.0"
	protocolTLS   = "tls"

	dnsLimit       = 3 * time.Second
	connectLimit   = 5 * time.Second
	handshakeLimit = 5 * time.Second
	totalLimit     = 15 * time.Second

	maxAddresses  = 16
	maxParallel   = 8
	maxChainBytes = 100 << 10

	maxRequestIDBytes = 128
)

var (
	// ErrPortNotAllowed reports a port outside the allowlist.
	ErrPortNotAllowed = errors.New("port not allowed")
	// ErrInvalidRequest reports a request that the probe does not understand.
	ErrInvalidRequest = errors.New("invalid request")
)

var allowedPorts = []uint16{443}

// Request names the endpoint to check.
type Request struct {
	Hostname  string `json:"hostname"`
	Port      uint16 `json:"port"`
	Protocol  string `json:"protocol"`
	RequestID string `json:"request_id"`
}

// Result is what one check observed, and the findings drawn from it.
type Result struct {
	SchemaVersion       string                 `json:"schema_version"`
	RequestID           string                 `json:"request_id"`
	Target              Target                 `json:"target"`
	Vantage             Vantage                `json:"vantage"`
	StartedAt           time.Time              `json:"started_at"`
	DurationMS          int64                  `json:"duration_ms"`
	DNS                 DNS                    `json:"dns"`
	Endpoints           []Endpoint             `json:"endpoints"`
	Certificates        map[string]Certificate `json:"certificates"` // by SHA-256 fingerprint
	CertificatesOmitted int                    `json:"certificates_omitted"`
	RulesetVersion      string                 `json:"ruleset_version"`
	Findings            []Finding              `json:"findings"`
}

// Target is the endpoint as checked, with its hostname normalized.
type Target struct {
	Hostname string `json:"hostname"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
}

// Vantage describes the probe that ran the check.
type Vantage struct {
	Region       string `json:"region"`
	ProbeVersion string `json:"probe_version"`
	RootBundle   string `json:"root_bundle"`
}

// Endpoint is the outcome for one address. The fields after Reason are empty if
// no certificate was read.
type Endpoint struct {
	IP           netip.Addr  `json:"ip"`
	Status       Status      `json:"status"`
	Reason       string      `json:"reason,omitempty"`
	LeafSHA256   string      `json:"leaf_sha256,omitempty"`
	ChainSHA256  []string    `json:"chain_sha256,omitempty"` // as served, leaf first
	ChainOmitted int         `json:"chain_omitted,omitempty"`
	TLSVersion   string      `json:"tls_version,omitempty"`
	Cipher       string      `json:"cipher,omitempty"`
	KeyExchange  string      `json:"key_exchange,omitempty"`
	Validation   *Validation `json:"validation,omitempty"`
	HandshakeMS  *int64      `json:"handshake_ms,omitempty"`
}

// Checker runs checks. It is safe for concurrent use.
type Checker struct {
	vantage Vantage
	roots   *x509.CertPool
	lookup  lookupFunc
	dial    dialFunc
}

// New returns a Checker that uses the resolvers in /etc/resolv.conf and
// Mozilla's trusted roots. Region and version are reported in each result.
func New(region, version string) (*Checker, error) {
	roots, err := mozillaRoots()
	if err != nil {
		return nil, err
	}
	bundleDate, err := rootBundleDate()
	if err != nil {
		return nil, err
	}
	dns, err := newDNSClient("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	return &Checker{
		vantage: Vantage{Region: region, ProbeVersion: version, RootBundle: bundleDate},
		roots:   roots,
		lookup:  dns.lookup,
		dial:    dialTCP,
	}, nil
}

// Check resolves the host and checks every address. A failed lookup or address
// is part of the result. Check returns an error only for a request it rejects,
// which wraps [ErrInvalidHostname], [ErrPortNotAllowed] or [ErrInvalidRequest],
// if ctx ends first, or if a fault of the probe prevents the findings.
func (c *Checker) Check(ctx context.Context, req Request) (*Result, error) {
	if req.Protocol != protocolTLS {
		return nil, fmt.Errorf("%w: unknown protocol %q", ErrInvalidRequest, req.Protocol)
	}
	if !slices.Contains(allowedPorts, req.Port) {
		return nil, fmt.Errorf("%w: %d", ErrPortNotAllowed, req.Port)
	}
	if len(req.RequestID) > maxRequestIDBytes {
		return nil, fmt.Errorf("%w: request ID longer than %d bytes", ErrInvalidRequest, maxRequestIDBytes)
	}
	host, err := normalizeHost(req.Hostname)
	if err != nil {
		return nil, err
	}

	started := time.Now()
	// The findings must agree with the time that the result reports. started
	// keeps its monotonic clock, which measures the duration.
	now := started.UTC().Truncate(time.Second)
	checkCtx, cancel := context.WithTimeout(ctx, totalLimit)
	defer cancel()

	dns, ips := resolve(checkCtx, c.lookup, host)
	addrs := make([]netip.AddrPort, len(ips))
	for i, ip := range ips {
		addrs[i] = netip.AddrPortFrom(ip, req.Port)
	}
	attempts := tryAll(checkCtx, c.dial, host, addrs)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	endpoints := make([]Endpoint, len(ips))
	chains := make([][]Certificate, len(ips))
	observations := make([]observation, len(ips))
	for i, a := range attempts {
		d := c.describe(host, ips[i], a, now)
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
