// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"crypto/x509"
	"errors"
	"fmt"
	"iter"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/crypto/x509roots/fallback/bundle"
)

const rootsModule = "golang.org/x/crypto/x509roots/fallback"

// mozillaRoots returns Mozilla's trusted roots. The host's own roots are not
// used, so that every probe reaches the same verdict.
func mozillaRoots() (*x509.CertPool, error) {
	return rootPool(bundle.Roots())
}

// rootPool keeps the constraint of each root, such as the date after which
// Mozilla distrusts what it issues.
func rootPool(roots iter.Seq[bundle.Root]) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	for root := range roots {
		cert, err := x509.ParseCertificate(root.Certificate)
		if err != nil {
			return nil, fmt.Errorf("parsing root certificate: %w", err)
		}
		if root.Constraint == nil {
			pool.AddCert(cert)
		} else {
			pool.AddCertWithConstraint(cert, root.Constraint)
		}
	}
	return pool, nil
}

// rootBundleDate returns the publication date of the roots compiled in.
func rootBundleDate() (string, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", errors.New("binary has no build information")
	}
	for _, dep := range info.Deps {
		if dep.Path == rootsModule {
			return pseudoVersionDate(dep.Version)
		}
	}
	return "", fmt.Errorf("build information does not list %s", rootsModule)
}

// pseudoVersionDate extracts the date from a version such as
// v0.0.0-20261222204925-9fdfd382df7f. The roots module has no tagged releases.
func pseudoVersionDate(version string) (string, error) {
	parts := strings.Split(version, "-")
	if len(parts) != 3 {
		return "", fmt.Errorf("version %q of %s has no date", version, rootsModule)
	}
	published, err := time.Parse("20060102150405", parts[1])
	if err != nil {
		return "", fmt.Errorf("version %q of %s has no date: %w", version, rootsModule, err)
	}
	return published.Format(time.DateOnly), nil
}
