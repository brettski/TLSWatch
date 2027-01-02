// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// fakeNetwork replaces sockets, so that these tests can run on a fake clock.
type fakeNetwork struct {
	config   *tls.Config
	behavior map[string]string // by address; the default is "drop"

	mu       sync.Mutex
	attempts map[string]int
}

func (n *fakeNetwork) dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	ip := addr.Addr().String()
	n.mu.Lock()
	if n.attempts == nil {
		n.attempts = map[string]int{}
	}
	n.attempts[ip]++
	attempt := n.attempts[ip]
	n.mu.Unlock()

	switch behavior := n.behavior[ip]; {
	case behavior == "serve", behavior == "serve second attempt" && attempt == 2,
		behavior == "serve first attempt" && attempt == 1:
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			tls.Server(server, n.config).Handshake()
			server.Read(make([]byte, 1)) // until the probe closes
		}()
		return client, nil
	case behavior == "silent":
		return silentConn(), nil
	case behavior == "reset":
		return nil, os.NewSyscallError("connect", syscall.ECONNRESET)
	case behavior == "refuse", behavior == "refuse second attempt" && attempt == 2:
		return nil, syscall.ECONNREFUSED
	default:
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

// silentConn returns a connection to a server that reads and never answers.
func silentConn() net.Conn {
	client, server := net.Pipe()
	go io.Copy(io.Discard, server) // until the probe closes
	return client
}

func outcome(e Endpoint) string {
	if e.Reason == "" {
		return string(e.Status)
	}
	return string(e.Status) + " " + e.Reason
}

func TestCheckTimeLimits(t *testing.T) {
	const google, cloudflare = "2001:4860:4860::8888", "2606:4700:4700::1111"
	ca := newTestCA(t)
	config := &tls.Config{Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))}}

	tests := []struct {
		name     string
		addrs    []string
		behavior map[string]string
		want     []string
		// Attempts for each address. The time alone does not show them, because
		// a refusal takes none.
		wantAttempts []int
		wantTime     time.Duration
	}{
		{
			name:  "a lost first attempt is retried",
			addrs: []string{"8.0.0.1"}, behavior: map[string]string{"8.0.0.1": "serve second attempt"},
			want: []string{"ok"}, wantAttempts: []int{2}, wantTime: 5 * time.Second,
		},
		{
			name:  "no answer to either attempt",
			addrs: []string{"8.0.0.1", "8.0.0.2"}, behavior: map[string]string{"8.0.0.2": "serve"},
			want: []string{"timeout connect_timeout", "ok"}, wantAttempts: []int{2, 1}, wantTime: 10 * time.Second,
		},
		{
			name:  "server accepts and stays silent",
			addrs: []string{"8.0.0.1"}, behavior: map[string]string{"8.0.0.1": "silent"},
			want: []string{"timeout handshake_timeout"}, wantAttempts: []int{2}, wantTime: 10 * time.Second,
		},
		{
			name:  "a refused second attempt counts",
			addrs: []string{"8.0.0.1"}, behavior: map[string]string{"8.0.0.1": "refuse second attempt"},
			want: []string{"connect_failed connection_refused"}, wantAttempts: []int{2}, wantTime: 5 * time.Second,
		},
		{
			name:  "a refused address is not retried",
			addrs: []string{"8.0.0.1"}, behavior: map[string]string{"8.0.0.1": "refuse"},
			want: []string{"connect_failed connection_refused"}, wantAttempts: []int{1},
		},
		{
			name:  "probe has no IPv6",
			addrs: []string{"8.0.0.1", "2600::1"}, behavior: map[string]string{"8.0.0.1": "serve"},
			want: []string{"ok", "not_tested ipv6_unavailable"}, wantAttempts: []int{1, 1}, wantTime: 5 * time.Second,
		},
		{
			name:  "probe has IPv6 and the address is down",
			addrs: []string{"2600::1"}, behavior: map[string]string{cloudflare: "refuse", google: "serve"},
			want: []string{"timeout connect_timeout"}, wantAttempts: []int{2}, wantTime: 10 * time.Second,
		},
		{
			name:  "another IPv6 address proves that IPv6 works",
			addrs: []string{"2600::1", "2600::2"}, behavior: map[string]string{"2600::2": "refuse"},
			want: []string{"timeout connect_timeout", "connect_failed connection_refused"}, wantAttempts: []int{2, 1}, wantTime: 10 * time.Second,
		},
		{
			name:  "a reset also proves that IPv6 works",
			addrs: []string{"2600::1", "2600::2"}, behavior: map[string]string{"2600::2": "reset"},
			want: []string{"timeout connect_timeout", "connect_failed connection_reset"}, wantAttempts: []int{2, 1}, wantTime: 10 * time.Second,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				network := &fakeNetwork{config: config, behavior: tt.behavior}
				checker := &Checker{roots: ca.roots, lookup: staticDNS(tt.addrs...), dial: network.dial}
				start := time.Now()
				result := mustCheck(t, checker)
				if elapsed := time.Since(start); elapsed != tt.wantTime {
					t.Errorf("check took %v, want %v", elapsed, tt.wantTime)
				}
				var got []string
				for i, e := range result.Endpoints {
					got = append(got, outcome(e))
					if e.IP.String() != tt.addrs[i] {
						t.Errorf("endpoint %d = %v, want %s", i, e.IP, tt.addrs[i])
					}
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("endpoints = %q, want %q", got, tt.want)
				}
				var attempts []int
				for _, addr := range tt.addrs {
					attempts = append(attempts, network.attempts[addr])
				}
				if !slices.Equal(attempts, tt.wantAttempts) {
					t.Errorf("attempts for %q = %v, want %v", tt.addrs, attempts, tt.wantAttempts)
				}
			})
		})
	}
}

// Sixteen silent servers need 20 seconds for a first attempt each. The check
// must stop at 15 and say which addresses it did not finish.
func TestCheckStopsAtTotalLimit(t *testing.T) {
	tests := []struct {
		name       string
		lookupTime time.Duration
		early      time.Duration // how long before the deadline the dialer gives up
	}{
		{"during a handshake", 0, 0},
		{"while connecting", 2 * time.Second, 0},
		// The real dialer has its own timer, which can fire just before ctx ends.
		{"while connecting, with ctx still open", 2 * time.Second, time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var addrs []string
				for i := range 16 {
					addrs = append(addrs, fmt.Sprintf("8.0.0.%d", i+1))
				}
				lookup := func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
					time.Sleep(tt.lookupTime)
					return staticDNS(addrs...)(ctx, host, qtype)
				}
				// Connecting takes just under its limit, and the handshake never ends.
				dial := func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
					const connectTime = 5*time.Second - 2*time.Millisecond
					deadline, _ := ctx.Deadline()
					if left := time.Until(deadline) - tt.early; left < connectTime {
						time.Sleep(left)
						return nil, &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}
					}
					time.Sleep(connectTime)
					return silentConn(), nil
				}
				start := time.Now()
				result := mustCheck(t, &Checker{lookup: lookup, dial: dial})
				if elapsed := time.Since(start); elapsed != 15*time.Second-tt.early {
					t.Errorf("check took %v, want %v", elapsed, 15*time.Second-tt.early)
				}
				counts := map[string]int{}
				for _, e := range result.Endpoints {
					counts[outcome(e)]++
				}
				if counts["timeout handshake_timeout"] != 8 || counts["not_tested time_limit"] != 8 {
					t.Errorf("outcomes = %v, want 8 handshake timeouts and 8 not tested", counts)
				}
			})
		})
	}
}

// An address that starts too late to use its full limits, but answers in time,
// must get its real outcome. Eight silent servers hold it back until 11 seconds.
func TestCheckReportsLateAnswer(t *testing.T) {
	ca := newTestCA(t)
	tests := []struct {
		name     string
		behavior string
		config   *tls.Config
		want     string
	}{
		{name: "refuses", behavior: "refuse", want: "connect_failed connection_refused"},
		{
			name: "sends an alert", behavior: "serve", want: "tls_failed alert_internal_error",
			config: &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
				return nil, errors.New("no certificate")
			}},
		},
		{
			name: "requires a client certificate", behavior: "serve", want: "ok",
			config: &tls.Config{
				Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))},
				ClientAuth:   tls.RequireAnyClientCert,
				MaxVersion:   tls.VersionTLS12,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const late = "8.0.0.9"
				var addrs []string
				behavior := map[string]string{late: tt.behavior}
				for i := range 8 {
					addr := fmt.Sprintf("8.0.0.%d", i+1)
					addrs = append(addrs, addr)
					behavior[addr] = "silent"
				}
				addrs = append(addrs, late)
				network := &fakeNetwork{config: tt.config, behavior: behavior}
				var lateStart time.Duration
				start := time.Now()
				dial := func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
					if addr.Addr().String() == late {
						lateStart = time.Since(start)
					} else {
						time.Sleep(4 * time.Second)
					}
					return network.dial(ctx, addr)
				}
				lookup := func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
					time.Sleep(2 * time.Second)
					return staticDNS(addrs...)(ctx, host, qtype)
				}
				result := mustCheck(t, &Checker{roots: ca.roots, lookup: lookup, dial: dial})
				if lateStart != 11*time.Second {
					t.Fatalf("late address started at %v, want 11s", lateStart)
				}
				if got := outcome(result.Endpoints[8]); got != tt.want {
					t.Errorf("late address = %q, want %q", got, tt.want)
				}
			})
		})
	}
}

func TestCheckLimitsLookupTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lookup := func(ctx context.Context, _ string, _ dnsmessage.Type) (dnsAnswer, error) {
			<-ctx.Done()
			return dnsAnswer{}, ctx.Err()
		}
		start := time.Now()
		result := mustCheck(t, &Checker{lookup: lookup})
		if elapsed := time.Since(start); elapsed != 3*time.Second || result.DNS.Status != DNSLookupFailed {
			t.Errorf("silent resolver: %q after %v, want lookup_failed after 3s", result.DNS.Status, elapsed)
		}
	})
}

// The first attempt reads the certificate and stalls, and the second cannot
// connect. The certificate must not be lost.
func TestRetryKeepsCertificate(t *testing.T) {
	ca := newTestCA(t)
	config := &tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))},
		MaxVersion:   tls.VersionTLS12,
		VerifyConnection: func(tls.ConnectionState) error {
			time.Sleep(6 * time.Second) // after the certificate was sent
			return nil
		},
	}
	synctest.Test(t, func(t *testing.T) {
		network := &fakeNetwork{
			config:   config,
			behavior: map[string]string{"8.0.0.1": "serve first attempt"},
		}
		got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
		if outcome(got) != "timeout handshake_timeout" || got.LeafSHA256 == "" {
			t.Errorf("endpoint = %q with leaf %q, want timeout handshake_timeout with a leaf", outcome(got), got.LeafSHA256)
		}
	})
}

// A server that stalls once after its certificate and then completes is healthy.
func TestRetryReplacesStalledHandshake(t *testing.T) {
	ca := newTestCA(t)
	var stalled atomic.Bool
	config := &tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, leafTemplate(), ecdsaKey(t))},
		MaxVersion:   tls.VersionTLS12,
		VerifyConnection: func(tls.ConnectionState) error {
			if !stalled.Swap(true) {
				time.Sleep(6 * time.Second) // after the certificate was sent
			}
			return nil
		},
	}
	synctest.Test(t, func(t *testing.T) {
		network := &fakeNetwork{config: config, behavior: map[string]string{"8.0.0.1": "serve"}}
		got := mustCheck(t, &Checker{roots: ca.roots, lookup: staticDNS("8.0.0.1"), dial: network.dial}).Endpoints[0]
		time.Sleep(5 * time.Second) // the stalled server goroutine must end within the test
		if outcome(got) != "ok" || network.attempts["8.0.0.1"] != 2 {
			t.Errorf("endpoint = %q after %d attempts, want ok after 2", outcome(got), network.attempts["8.0.0.1"])
		}
	})
}

// The first attempt cannot connect, and the total limit cuts off the second
// after it read the certificate.
func TestRetryAddsCertificate(t *testing.T) {
	ca := newTestCA(t)
	// Even a certificate for another name gives no finding, because the address
	// was not tested.
	template := leafTemplate()
	template.DNSNames = []string{"other.tlswatch-test.com"}
	config := &tls.Config{
		Certificates: []tls.Certificate{ca.issue(t, template, ecdsaKey(t))},
		MaxVersion:   tls.VersionTLS12,
		VerifyConnection: func(tls.ConnectionState) error {
			time.Sleep(6 * time.Second) // after the certificate was sent
			return nil
		},
	}
	synctest.Test(t, func(t *testing.T) {
		network := &fakeNetwork{config: config, behavior: map[string]string{"8.0.0.1": "serve second attempt"}}
		dial := func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			conn, err := network.dial(ctx, addr)
			if err == nil {
				time.Sleep(4 * time.Second)
			}
			return conn, err
		}
		lookup := func(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
			time.Sleep(2 * time.Second)
			return staticDNS("8.0.0.1")(ctx, host, qtype)
		}
		result := mustCheck(t, &Checker{roots: ca.roots, lookup: lookup, dial: dial})
		got := result.Endpoints[0]
		time.Sleep(5 * time.Second) // the server goroutine must end within the test
		if outcome(got) != "not_tested time_limit" || got.LeafSHA256 == "" {
			t.Errorf("endpoint = %q with leaf %q, want not_tested time_limit with a leaf", outcome(got), got.LeafSHA256)
		}
		if len(result.Findings) != 0 {
			t.Errorf("findings = %+v, want none", result.Findings)
		}
	})
}

func TestCheckEndsWithCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		checker := &Checker{lookup: staticDNS("8.0.0.1"), dial: new(fakeNetwork).dial}
		result, err := checker.Check(ctx, Request{Hostname: testHost, Port: 443, Protocol: "tls"})
		if err == nil {
			t.Errorf("Check returned %+v after the caller gave up, want an error", result)
		}
	})
}
