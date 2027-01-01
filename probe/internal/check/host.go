// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrInvalidHostname reports a hostname that the probe does not check.
var ErrInvalidHostname = errors.New("invalid hostname")

// ErrReservedHostname reports a hostname that never names a public host.
var ErrReservedHostname = errors.New("reserved hostname")

// reservedDomains never name a public server. Domains such as example.com are
// absent because they resolve and serve certificates.
var reservedDomains = []string{
	"alt", "example", "home.arpa", "internal", "invalid", "local", "localhost", "onion", "test",
}

// normalizeHost returns host in lower case without a trailing dot. It accepts
// ASCII only: callers convert an international name to its xn-- form first.
func normalizeHost(host string) (string, error) {
	// Check this first: ToLower turns some other characters into ASCII letters.
	if strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", fmt.Errorf("%w: %q is not ASCII", ErrInvalidHostname, host)
	}
	name := strings.ToLower(strings.TrimSuffix(host, "."))
	if len(name) > 253 {
		return "", fmt.Errorf("%w: longer than 253 characters", ErrInvalidHostname)
	}
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("%w: %q has a single label", ErrInvalidHostname, host)
	}
	for _, label := range labels {
		if !validLabel(label) {
			return "", fmt.Errorf("%w: %q is not a hostname", ErrInvalidHostname, host)
		}
	}
	// No top-level domain starts with a digit, but every IPv4 notation ends in
	// a part that does, including short and hexadecimal ones.
	if last := labels[len(labels)-1]; last[0] >= '0' && last[0] <= '9' {
		return "", fmt.Errorf("%w: %q is an IP address", ErrInvalidHostname, host)
	}
	for _, domain := range reservedDomains {
		if name == domain || strings.HasSuffix(name, "."+domain) {
			return "", fmt.Errorf("%w: %q", ErrReservedHostname, host)
		}
	}
	return name, nil
}

// validLabel allows underscores, which some served hostnames contain.
func validLabel(label string) bool {
	if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, r := range label {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}
