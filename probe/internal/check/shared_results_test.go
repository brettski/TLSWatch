// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"
)

// The web tests read the same results and check what the page says about them.
// This one checks that the probe gives those findings, in that order, for
// certificates like the ones in each result.
func TestSharedResults(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/results.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name string
		// WebOnly marks a result that this version of the probe never sends.
		WebOnly bool `json:"web_only"`
		Result  Result
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	keys := map[string]crypto.Signer{"ECDSA-P256": ecdsaKey(t), "RSA-2048": rsaKey(t)}
	covered := map[string]bool{}
	for _, tt := range cases {
		if tt.WebOnly {
			continue
		}
		t.Run(tt.Name, func(t *testing.T) {
			certs := map[string]*x509.Certificate{}
			labels := map[string]string{} // names in the file, by real fingerprint
			for label, c := range tt.Result.Certificates {
				certs[label] = certificateLike(t, c, keys[c.KeyAlgorithm])
				labels[fingerprint(certs[label])] = label
			}
			var observations []observation
			for _, e := range tt.Result.Endpoints {
				o := observation{endpoint: e}
				var chain []*x509.Certificate
				for _, label := range e.ChainSHA256 {
					chain = append(chain, certs[label])
				}
				if chain != nil {
					o.leaf = newLeafFacts(chain, *e.Validation, tt.Result.StartedAt)
				}
				observations = append(observations, o)
			}
			got, err := evaluate(tt.Result.Target.Hostname, tt.Result.DNS, observations, tt.Result.StartedAt)
			if err != nil {
				t.Fatal(err)
			}
			for i := range got {
				got[i].LeafSHA256 = labels[got[i].LeafSHA256]
				got[i].NewerLeafSHA256 = labels[got[i].NewerLeafSHA256]
			}
			if got, want := asJSON(t, got), asJSON(t, tt.Result.Findings); got != want {
				t.Errorf("findings:\n%s\nwant:\n%s", got, want)
			}
		})
		for _, f := range tt.Result.Findings {
			covered[strings.TrimSpace(f.Code+" "+f.Cause)] = true
			covered[f.Code] = true
			if f.Code == "cert_expired" && f.NewerLeafSHA256 != "" {
				covered["cert_expired, replaced elsewhere"] = true
			}
		}
	}
	checkCovered(t, covered)
}

// checkCovered fails if the probe can report something that the file leaves
// out, because the page's text for it would then be untested.
func checkCovered(t *testing.T, covered map[string]bool) {
	t.Helper()
	want := []string{"dns_name_not_found", "dns_no_addresses", "dns_lookup_failed", "cert_expired, replaced elsewhere"}
	want = append(want, findingCodes...)
	for _, cause := range findingCauses {
		switch cause {
		case causeSelfSigned, causeIncomplete, causeLikelyIncomplete, causeExpiredIntermediate, causeOther:
			want = append(want, "chain_untrusted "+cause)
		default:
			want = append(want, "endpoint_failed "+cause)
		}
	}
	for _, finding := range want {
		if !covered[finding] {
			t.Errorf("results.json has no case with %s", finding)
		}
	}
}

// certificateLike makes a certificate with the names, dates and type of key of
// c. Its signature is not one of the issuer, because the findings take the
// trust from the validation in the result.
func certificateLike(t *testing.T, c Certificate, key crypto.Signer) *x509.Certificate {
	t.Helper()
	if key == nil {
		t.Fatalf("no key of type %q", c.KeyAlgorithm)
	}
	return sign(t, &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkixName(c.Subject),
		DNSNames:     c.Names,
		NotBefore:    c.NotBefore,
		NotAfter:     c.NotAfter,
	}, &x509.Certificate{Subject: pkixName(c.Issuer)}, key.Public(), key)
}

func pkixName(n Name) pkix.Name {
	name := pkix.Name{CommonName: n.CommonName}
	if n.Organization != "" {
		name.Organization = []string{n.Organization}
	}
	return name
}

func asJSON(t *testing.T, findings []Finding) string {
	t.Helper()
	data, err := json.MarshalIndent(findings, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
