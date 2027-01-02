// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// The web tests read the same file, so that both accept the same hostnames.
func TestNormalizeHost(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/hostnames.json")
	if err != nil {
		t.Fatal(err)
	}
	var hosts struct {
		Accepted map[string]string
		Invalid  []string
		Reserved []string
	}
	if err := json.Unmarshal(data, &hosts); err != nil {
		t.Fatal(err)
	}
	if len(hosts.Accepted) == 0 || len(hosts.Invalid) == 0 || len(hosts.Reserved) == 0 {
		t.Fatal("hostnames.json has an empty list")
	}

	for host, want := range hosts.Accepted {
		if got, err := normalizeHost(host); got != want || err != nil {
			t.Errorf("normalizeHost(%q) = %q, %v, want %q", host, got, err, want)
		}
	}
	for _, host := range hosts.Invalid {
		if got, err := normalizeHost(host); !errors.Is(err, ErrInvalidHostname) {
			t.Errorf("normalizeHost(%q) = %q, %v, want ErrInvalidHostname", host, got, err)
		}
	}
	for _, host := range hosts.Reserved {
		if got, err := normalizeHost(host); !errors.Is(err, ErrReservedHostname) || errors.Is(err, ErrInvalidHostname) {
			t.Errorf("normalizeHost(%q) = %q, %v, want ErrReservedHostname only", host, got, err)
		}
	}
}

func TestNormalizeHostLength(t *testing.T) {
	longest := strings.Repeat("a.", 125) + "com"
	if _, err := normalizeHost(longest); err != nil {
		t.Errorf("a name of %d characters: %v, want none", len(longest), err)
	}
	if _, err := normalizeHost("a" + longest); !errors.Is(err, ErrInvalidHostname) {
		t.Errorf("a name of %d characters: %v, want ErrInvalidHostname", len(longest)+1, err)
	}
}
