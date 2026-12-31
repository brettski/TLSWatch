// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeHost(t *testing.T) {
	accepted := map[string]string{
		"WWW.Example.COM.":          "www.example.com",
		"xn--bcher-kva.example.com": "xn--bcher-kva.example.com",
		"my_app.example.com":        "my_app.example.com",
		"1.example.com":             "1.example.com",
		"notlocalhost.com":          "notlocalhost.com",
		"internal.example.com":      "internal.example.com",
	}
	for host, want := range accepted {
		if got, err := normalizeHost(host); got != want || err != nil {
			t.Errorf("normalizeHost(%q) = %q, %v, want %q", host, got, err, want)
		}
	}

	rejected := []string{
		"", ".", "example", "example.com..", "a..com", "-a.example.com",
		"127.0.0.1", "127.1", "0x7f.0x1", "::1", "[::1]", "::ffff:127.0.0.1",
		"foo.localhost", "metadata.google.internal", "printer.local", "nas.home.arpa",
		"https://example.com", "example.com:443", "example.com/", "a b.com", "a\n.com",
		"bücher.example.com", "\u212Aelvin.example.com", // the Kelvin sign lowers to k
		"a.alt", "www.example", "a.invalid", "abc.onion", "a.test",
		strings.Repeat("a", 64) + ".com",
		strings.Repeat("a.", 127) + "com",
	}
	for _, host := range rejected {
		if got, err := normalizeHost(host); !errors.Is(err, ErrInvalidHostname) {
			t.Errorf("normalizeHost(%q) = %q, %v, want ErrInvalidHostname", host, got, err)
		}
	}
}
