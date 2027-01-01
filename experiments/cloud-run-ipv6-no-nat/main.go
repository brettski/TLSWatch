// SPDX-License-Identifier: AGPL-3.0-only

// Command ipv6test is a temporary Cloud Run service that reports whether its
// outbound IPv4 and IPv6 connections work, and which source addresses they use.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"
)

const (
	attemptTimeout = 5 * time.Second
	attempts       = 3
	// Google documents connection delays of a minute or more at start-up.
	warmUpLimit = 150 * time.Second
)

type target struct {
	host       string
	cloudflare bool
}

// The verdict needs one Cloudflare and one other endpoint. Google hosts are
// left out: reaching them does not prove that the internet is reachable.
var targets = []target{
	{"www.cloudflare.com", true},
	{"www.wikipedia.org", false},
	{"www.debian.org", false},
}

// Each of these returns the caller's address and has IPv4 and IPv6 addresses.
var echoURLs = []string{
	"https://www.cloudflare.com/cdn-cgi/trace",
	"https://api64.ipify.org/",
}

// The probe connects to these two to tell whether its own IPv6 works. If only
// Google's answers, that check would be misled. Keep them as in probe/.
var resolvers = []struct{ name, addr string }{
	{"Google", "[2001:4860:4860::8888]:443"},
	{"Cloudflare", "[2606:4700:4700::1111]:443"},
}

type status string

const (
	pass    status = "pass"
	fail    status = "fail"
	unknown status = "unknown"
)

// dialTLS resolves host once in the given family ("ip4" or "ip6") and
// completes a verified TLS handshake with the first address.
func dialTLS(ctx context.Context, family, host string) (*tls.Conn, netip.Addr, error) {
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, family, host)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if len(addrs) == 0 {
		return nil, netip.Addr{}, errors.New("no address found")
	}
	addr := addrs[0].Unmap()
	d := tls.Dialer{Config: &tls.Config{ServerName: host}}
	c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, 443).String())
	if err != nil {
		return nil, addr, err
	}
	return c.(*tls.Conn), addr, nil
}

// handshake tries dialTLS several times and describes the result.
func handshake(ctx context.Context, family, host string) (bool, string) {
	var addr netip.Addr
	var err error
	for range attempts {
		var c *tls.Conn
		actx, cancel := context.WithTimeout(ctx, attemptTimeout)
		c, addr, err = dialTLS(actx, family, host)
		cancel()
		if err == nil {
			version := tls.VersionName(c.ConnectionState().Version)
			c.Close()
			return true, fmt.Sprintf("%s %s", addr, version)
		}
	}
	return false, fmt.Sprintf("%s error: %v", addr, err)
}

// sourceAddr asks an external service which address the request came from.
func sourceAddr(ctx context.Context, family, url string) (netip.Addr, error) {
	client := http.Client{
		Timeout: attemptTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialTLSContext: func(ctx context.Context, _, hostport string) (net.Conn, error) {
				host, _, err := net.SplitHostPort(hostport)
				if err != nil {
					return nil, err
				}
				c, _, err := dialTLS(ctx, family, host)
				if err != nil {
					return nil, err
				}
				return c, nil
			},
		},
	}
	var lastErr error
	for range attempts {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return netip.Addr{}, err
		}
		res, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 4096))
		res.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if res.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("HTTP status %d", res.StatusCode)
			continue
		}
		return parseEcho(string(body))
	}
	return netip.Addr{}, lastErr
}

// parseEcho reads a bare address, or the "ip=" line of a Cloudflare trace.
func parseEcho(body string) (netip.Addr, error) {
	for line := range strings.Lines(body) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ip="); ok {
			return netip.ParseAddr(v)
		}
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(body))
	if err != nil {
		return netip.Addr{}, errors.New("response holds no IP address")
	}
	return addr, nil
}

// tlsStatus passes when Cloudflare and at least one other endpoint answered.
func tlsStatus(ok map[string]bool) status {
	var cloudflare, other bool
	for _, t := range targets {
		if ok[t.host] {
			cloudflare = cloudflare || t.cloudflare
			other = other || !t.cloudflare
		}
	}
	if cloudflare && other {
		return pass
	}
	return fail
}

// sourceStatus passes when every reported address is inside want. It is
// unknown when no service answered or there is no range to compare with.
func sourceStatus(seen []netip.Addr, want netip.Prefix) status {
	if len(seen) == 0 || !want.IsValid() {
		return unknown
	}
	for _, a := range seen {
		if !want.Contains(a) {
			return fail
		}
	}
	return pass
}

// firstConnection records how long after start-up a family first connected.
type firstConnection struct {
	done  chan struct{}
	after time.Duration
	err   error
}

func watchFirstConnection(start time.Time, family string) *firstConnection {
	f := &firstConnection{done: make(chan struct{})}
	go func() {
		defer close(f.done)
		for time.Since(start) < warmUpLimit {
			ctx, cancel := context.WithTimeout(context.Background(), attemptTimeout)
			c, _, err := dialTLS(ctx, family, targets[0].host)
			cancel()
			f.err = err
			if err == nil {
				c.Close()
				f.after = time.Since(start)
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
	return f
}

func (f *firstConnection) String() string {
	if f.err != nil {
		return fmt.Sprintf("none within %s, last error: %v", warmUpLimit, f.err)
	}
	return fmt.Sprintf("%.1f s after start", f.after.Seconds())
}

type server struct {
	round    string
	instance string
	want6    netip.Prefix // zero when the service has no network
	first4   *firstConnection
	first6   *firstConnection
}

func (s *server) report(w http.ResponseWriter, r *http.Request) {
	<-s.first4.done
	<-s.first6.done

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "instance %s\n", s.instance)
	fmt.Fprintf(w, "  interface addresses: %s\n", interfaceAddrs())
	fmt.Fprintf(w, "  local address used for public IPv4: %s\n", localAddr("1.1.1.1:443"))
	fmt.Fprintf(w, "  local address used for public IPv6: %s\n", localAddr(resolvers[1].addr))
	fmt.Fprintf(w, "  first IPv4 connection: %s\n", s.first4)
	fmt.Fprintf(w, "  first IPv6 connection: %s\n", s.first6)
	for _, t := range resolvers {
		fmt.Fprintf(w, "  IPv6 TCP to %s resolver: %s\n", t.name, tcpConnect(r.Context(), t.addr))
	}

	tls4, _ := s.checkFamily(r.Context(), w, "ip4")
	tls6, seen6 := s.checkFamily(r.Context(), w, "ip6")
	fmt.Fprintf(w, "RESULT round=%s tls4=%s tls6=%s source6=%s\n", s.round, tls4, tls6, sourceStatus(seen6, s.want6))
}

func (s *server) checkFamily(ctx context.Context, w io.Writer, family string) (status, []netip.Addr) {
	label := map[string]string{"ip4": "IPv4", "ip6": "IPv6"}[family]
	ok := map[string]bool{}
	for _, t := range targets {
		done, detail := handshake(ctx, family, t.host)
		ok[t.host] = done
		fmt.Fprintf(w, "  %s TLS %s: %s\n", label, t.host, detail)
	}
	var seen []netip.Addr
	for _, u := range echoURLs {
		addr, err := sourceAddr(ctx, family, u)
		if err != nil {
			fmt.Fprintf(w, "  %s source: error: %v\n", label, err)
			continue
		}
		seen = append(seen, addr)
		fmt.Fprintf(w, "  %s source: %s\n", label, addr)
	}
	return tlsStatus(ok), seen
}

// localAddr shows which local address the system picks for a destination, and
// so which interface the traffic leaves by. Nothing is sent.
func localAddr(dest string) string {
	c, err := net.Dial("udp", dest)
	if err != nil {
		return "error: " + err.Error()
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func tcpConnect(ctx context.Context, addr string) string {
	d := net.Dialer{Timeout: attemptTimeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "error: " + err.Error()
	}
	c.Close()
	return "connected"
}

func interfaceAddrs() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "error: " + err.Error()
	}
	var out []string
	for _, a := range addrs {
		out = append(out, a.String())
	}
	return strings.Join(out, ", ")
}

func main() {
	start := time.Now()
	var want6 netip.Prefix
	if v := os.Getenv("EXPECTED_IPV6"); v != "" {
		var err error
		if want6, err = netip.ParsePrefix(v); err != nil {
			log.Fatalf("EXPECTED_IPV6: %v", err)
		}
	}
	s := &server{
		round:    os.Getenv("ROUND"),
		instance: rand.Text()[:8],
		want6:    want6,
		first4:   watchFirstConnection(start, "ip4"),
		first6:   watchFirstConnection(start, "ip6"),
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	http.HandleFunc("GET /report", s.report)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
