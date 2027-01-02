// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"weak"
)

// largeChain is over the size that is read without a place among the large
// handshakes, and under the limit for a chain.
func largeChain(t *testing.T, ca *testCA) *tls.Config {
	t.Helper()
	cert := ca.issue(t, leafTemplate(), ecdsaKey(t))
	cert.Certificate = append(cert.Certificate, certificateOfSize(t, 20<<10))
	return &tls.Config{Certificates: []tls.Certificate{cert}}
}

// fillLargeHandshakes takes every place, as hostile servers could, and returns
// a function that frees one. The channel is new, because synctest needs one
// made inside its bubble.
func fillLargeHandshakes(t *testing.T) (free func()) {
	t.Helper()
	before := largeHandshakes
	t.Cleanup(func() { largeHandshakes = before })
	busy := make(chan struct{}, cap(before))
	// Written out, so that a higher limit fails the tests.
	for range 8 {
		busy <- struct{}{}
	}
	largeHandshakes = busy
	return func() { <-busy }
}

func TestLargeHandshakeWaitsForPlace(t *testing.T) {
	ca := newTestCA(t)
	large := largeChain(t, ca)
	small := &tls.Config{Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))}}
	tests := []struct {
		name     string
		config   *tls.Config
		freed    time.Duration // when a place is freed; 0 is never
		want     string
		wantTime time.Duration
	}{
		{"small chain needs no place", small, 0, "ok", 0},
		{"place freed in time", large, 3 * time.Second, "ok", 3 * time.Second},
		{"place freed after the first attempt", large, 7 * time.Second, "ok", 7 * time.Second},
		// The probe is busy, so the site must not be blamed.
		{"no place", large, 0, "not_tested time_limit", 15 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				free := fillLargeHandshakes(t)
				if tt.freed > 0 {
					time.AfterFunc(tt.freed, free)
				}
				network := &fakeNetwork{config: tt.config, behavior: map[string]string{"8.0.0.1": "serve"}}
				start := time.Now()
				got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
				if elapsed := time.Since(start); outcome(got) != tt.want || elapsed != tt.wantTime {
					t.Errorf("endpoint = %q after %v, want %q after %v", outcome(got), elapsed, tt.want, tt.wantTime)
				}
				if tt.freed > 0 && len(largeHandshakes) != cap(largeHandshakes)-1 {
					t.Errorf("%d places taken after the check, want %d", len(largeHandshakes), cap(largeHandshakes)-1)
				}
			})
		})
	}
}

// Without a wait, a stall is the fault of the site, and is tried again.
func TestLargeHandshakeStalls(t *testing.T) {
	ca := newTestCA(t)
	config := largeChain(t, ca)
	config.MaxVersion = tls.VersionTLS12
	config.VerifyConnection = func(tls.ConnectionState) error {
		time.Sleep(6 * time.Second) // after the certificate was sent
		return nil
	}
	synctest.Test(t, func(t *testing.T) {
		fillLargeHandshakes(t)() // one place is free
		network := &fakeNetwork{config: config, behavior: map[string]string{"8.0.0.1": "serve"}}
		got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
		time.Sleep(5 * time.Second) // the server goroutines must end within the test
		if outcome(got) != "timeout handshake_timeout" || network.attempts["8.0.0.1"] != 2 {
			t.Errorf("endpoint = %q after %d attempts, want timeout handshake_timeout after 2", outcome(got), network.attempts["8.0.0.1"])
		}
	})
}

// Three hostile checks, whose servers all stall, leave places for a fourth.
func TestStalledChecksLeavePlaces(t *testing.T) {
	ca := newTestCA(t)
	config := largeChain(t, ca)
	stalling := config.Clone()
	stalling.MaxVersion = tls.VersionTLS12
	stalling.VerifyConnection = func(tls.ConnectionState) error {
		time.Sleep(6 * time.Second) // after the certificate was sent
		return nil
	}
	synctest.Test(t, func(t *testing.T) {
		free := fillLargeHandshakes(t)
		for range 8 {
			free()
		}
		check := func(config *tls.Config, addrs ...string) *Result {
			network := &fakeNetwork{config: config, behavior: map[string]string{}}
			for _, addr := range addrs {
				network.behavior[addr] = "serve"
			}
			return mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS(addrs...), dial: network.dial})
		}
		for range 3 {
			go check(stalling, "8.0.0.1", "8.0.0.2", "8.0.0.3", "8.0.0.4")
		}
		time.Sleep(time.Second)
		start := time.Now()
		got := check(config, "8.0.0.9").Endpoints[0]
		if elapsed := time.Since(start); outcome(got) != "ok" || elapsed != 0 {
			t.Errorf("endpoint = %q after %v, want ok at once", outcome(got), elapsed)
		}
		time.Sleep(25 * time.Second) // the other checks must end within the test
	})
}

// The addresses of one site share its places. Each holds one for a second
// here, and all must still be read.
func TestSlowSiteWithLargeChains(t *testing.T) {
	ca := newTestCA(t)
	config := largeChain(t, ca)
	config.MaxVersion = tls.VersionTLS12
	config.VerifyConnection = func(tls.ConnectionState) error {
		time.Sleep(time.Second) // after the certificate was sent
		return nil
	}
	synctest.Test(t, func(t *testing.T) {
		free := fillLargeHandshakes(t)
		for range 8 {
			free()
		}
		network := &fakeNetwork{config: config, behavior: map[string]string{}}
		var addrs []string
		for i := range 16 {
			addrs = append(addrs, fmt.Sprintf("8.0.0.%d", i+1))
			network.behavior[addrs[i]] = "serve"
		}
		for _, e := range mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS(addrs...), dial: network.dial}).Endpoints {
			if outcome(e) != "ok" {
				t.Errorf("%v = %q, want ok", e.IP, outcome(e))
			}
		}
	})
}

// The addresses of a site wait for each other. A broken one among them must
// still be reported as broken, and the others as healthy.
func TestStalledAddressThatWaited(t *testing.T) {
	ca := newTestCA(t)
	slow := func(delay time.Duration) *tls.Config {
		config := largeChain(t, ca)
		config.MaxVersion = tls.VersionTLS12
		config.VerifyConnection = func(tls.ConnectionState) error {
			time.Sleep(delay) // after the certificate was sent
			return nil
		}
		return config
	}
	synctest.Test(t, func(t *testing.T) {
		free := fillLargeHandshakes(t)
		for range 8 {
			free()
		}
		const broken = "8.0.0.4"
		healthy := &fakeNetwork{config: slow(time.Second), behavior: map[string]string{
			"8.0.0.1": "serve", "8.0.0.2": "serve", "8.0.0.3": "serve",
		}}
		stalled := &fakeNetwork{config: slow(6 * time.Second), behavior: map[string]string{broken: "serve"}}
		dial := func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			if addr.Addr().String() == broken {
				time.Sleep(100 * time.Millisecond) // comes last, so it waits
				return stalled.dial(ctx, addr)
			}
			return healthy.dial(ctx, addr)
		}
		result := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1", "8.0.0.2", "8.0.0.3", broken), dial: dial})
		time.Sleep(10 * time.Second) // the server goroutines must end within the test
		for i, want := range []string{"ok", "ok", "ok", "timeout handshake_timeout"} {
			if got := outcome(result.Endpoints[i]); got != want {
				t.Errorf("%v = %q, want %q", result.Endpoints[i].IP, got, want)
			}
		}
	})
}

// An address that waited had no full attempt, so it goes before one that timed
// out, which may use up the time that is left.
func TestBusyIsRetriedBeforeTimeout(t *testing.T) {
	ca := newTestCA(t)
	config := largeChain(t, ca)
	synctest.Test(t, func(t *testing.T) {
		free := fillLargeHandshakes(t)
		time.AfterFunc(6*time.Second, free)
		const silent, waiting = "8.0.0.1", "8.0.0.2"
		network := &fakeNetwork{config: config, behavior: map[string]string{silent: "silent", waiting: "serve"}}
		start := time.Now()
		var mu sync.Mutex
		dialed := map[string][]time.Duration{}
		dial := func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			mu.Lock()
			dialed[addr.Addr().String()] = append(dialed[addr.Addr().String()], time.Since(start))
			mu.Unlock()
			return network.dial(ctx, addr)
		}
		mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS(silent, waiting), dial: dial})
		want := map[string][]time.Duration{silent: {0, 6 * time.Second}, waiting: {0, 5 * time.Second}}
		for addr, times := range want {
			if !slices.Equal(dialed[addr], times) {
				t.Errorf("%s was tried at %v, want %v", addr, dialed[addr], times)
			}
		}
	})
}

// A wait that fails must not use up the places of the check.
func TestBusyProbeRecovers(t *testing.T) {
	ca := newTestCA(t)
	config := largeChain(t, ca)
	synctest.Test(t, func(t *testing.T) {
		free := fillLargeHandshakes(t)
		time.AfterFunc(6*time.Second, free)
		network := &fakeNetwork{config: config, behavior: map[string]string{"8.0.0.1": "serve", "8.0.0.2": "serve", "8.0.0.3": "serve"}}
		for _, e := range mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1", "8.0.0.2", "8.0.0.3"), dial: network.dial}).Endpoints {
			if outcome(e) != "ok" {
				t.Errorf("%v = %q, want ok", e.IP, outcome(e))
			}
		}
	})
}

// A server that gives up while the probe is busy is not at fault. It is tried again.
func TestServerClosesDuringWait(t *testing.T) {
	ca := newTestCA(t)
	config := largeChain(t, ca)
	synctest.Test(t, func(t *testing.T) {
		free := fillLargeHandshakes(t)
		time.AfterFunc(3*time.Second, free)
		dial := func(context.Context, netip.AddrPort) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				server.SetDeadline(time.Now().Add(2 * time.Second))
				tls.Server(server, config).Handshake()
				server.Close()
			}()
			return client, nil
		}
		got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: dial}).Endpoints[0]
		if outcome(got) != "ok" {
			t.Errorf("endpoint = %q, want ok", outcome(got))
		}
	})
}

// crypto/tls accepts a certificate message of 256 KiB and parses it before the
// probe can see its size. The connection must end before that.
func TestHandshakeSizeLimits(t *testing.T) {
	read := func(t *testing.T) (int64, error) {
		client, server := net.Pipe()
		defer client.Close()
		go func() {
			for {
				if _, err := server.Write(make([]byte, 1000)); err != nil {
					return
				}
			}
		}()
		ctx, cancel := context.WithCancel(t.Context())
		cancel() // do not wait for a place
		m := meter{share: make(chan struct{}, 1)}
		defer m.release()
		return io.Copy(io.Discard, &meteredConn{Conn: client, ctx: ctx, meter: &m})
	}
	if n, err := read(t); n != 160<<10 || !errors.Is(err, errHandshakeTooLarge) {
		t.Errorf("with a place: read %d bytes, %v, want %d, %v", n, err, 160<<10, errHandshakeTooLarge)
	}
	fillLargeHandshakes(t)
	if n, err := read(t); n != 6<<10 || !errors.Is(err, context.Canceled) {
		t.Errorf("without a place: read %d bytes, %v, want %d, %v", n, err, 6<<10, context.Canceled)
	}
}

// Keeping the chains of many checks until their end would exhaust the memory.
func TestDescribeKeepsNoCertificate(t *testing.T) {
	ca := newTestCA(t)
	raw := ca.issue(t, leafTemplate(), ecdsaKey(t)).Certificate[0]
	cert, err := x509.ParseCertificate(raw)
	if err != nil {
		t.Fatal(err)
	}
	served := weak.Make(cert)
	checker := &Checker{roots: ca.roots}
	d := checker.describe(testHost, netip.MustParseAddr("8.0.0.1"),
		attempt{status: StatusOK, session: &session{chain: []*x509.Certificate{cert}}}, time.Now())
	runtime.GC()
	if served.Value() != nil {
		t.Error("the certificate is still in memory after describe")
	}
	if d.leaf == nil {
		t.Error("describe returned no certificate facts")
	}
	runtime.KeepAlive(d)
}
