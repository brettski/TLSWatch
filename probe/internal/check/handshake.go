// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"
)

// Status is the outcome of checking one address.
type Status string

const (
	StatusOK            Status = "ok"
	StatusConnectFailed Status = "connect_failed"
	StatusTimeout       Status = "timeout"
	StatusTLSFailed     Status = "tls_failed"
	StatusBlocked       Status = "blocked"
	StatusNotTested     Status = "not_tested"
)

// attempt is the outcome of one connection to one address.
type attempt struct {
	status Status
	reason string
	// reached is set if the address answered, even by refusing the connection.
	reached bool
	// session is nil if no certificate was read. It can be set for a failed
	// handshake, because the server sends its certificate early.
	session *session
}

// session holds what a server revealed during the handshake.
type session struct {
	chain       []*x509.Certificate
	version     uint16
	cipher      uint16
	keyExchange tls.CurveID
	duration    time.Duration
}

// dialFunc connects to an address that was already vetted.
type dialFunc func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)

func dialTCP(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	d := net.Dialer{KeepAlive: -1}
	return d.DialContext(ctx, "tcp", addr.String())
}

// tryAddress connects to addr and completes one TLS handshake with host as SNI.
func tryAddress(ctx context.Context, dial dialFunc, host string, addr netip.AddrPort) attempt {
	outOfTime := attempt{status: StatusNotTested, reason: "time_limit"}
	if ctx.Err() != nil {
		return outOfTime
	}

	connectCtx, cancel := context.WithTimeout(ctx, connectLimit)
	defer cancel()
	conn, err := dial(connectCtx, addr)
	if err != nil {
		// The whole check ran out of time before this address used up its own
		// limit, so nothing is known about the address.
		if ctx.Err() != nil {
			return outOfTime
		}
		return connectFailure(err)
	}
	defer conn.Close()

	handshakeCtx, cancel := context.WithTimeout(ctx, handshakeLimit)
	defer cancel()
	var clientCertRequested bool
	tlsConn := tls.Client(conn, clientConfig(host, &clientCertRequested))
	start := time.Now()
	err = tlsConn.HandshakeContext(handshakeCtx)
	duration := time.Since(start)

	result := attempt{status: StatusOK, reached: true}
	if state := tlsConn.ConnectionState(); len(state.PeerCertificates) > 0 {
		if chainSize(state.PeerCertificates) > maxChainBytes {
			return attempt{status: StatusTLSFailed, reason: "chain_too_large", reached: true}
		}
		result.session = &session{
			chain:       state.PeerCertificates,
			version:     state.Version,
			cipher:      state.CipherSuite,
			keyExchange: state.CurveID,
			duration:    duration,
		}
	}

	switch {
	case err == nil:
		tlsConn.Close() // the certificate is already read
	case ctx.Err() != nil:
		result.status, result.reason = StatusNotTested, "time_limit"
	case isTimeout(err):
		result.status, result.reason = StatusTimeout, "handshake_timeout"
	default:
		reason := handshakeFailure(err)
		// Before TLS 1.3, a server that requires a client certificate ends the
		// handshake here. That is not a fault, and its certificate was read.
		refusedClient := clientCertRequested && (reason == "connection_closed" || strings.HasPrefix(reason, "alert_"))
		if !refusedClient {
			result.status, result.reason = StatusTLSFailed, reason
		}
	}
	return result
}

// clientConfig returns the same settings for every address. It sets
// clientCertRequested if the server asks for a client certificate.
func clientConfig(host string, clientCertRequested *bool) *tls.Config {
	var suites []uint16
	for _, s := range tls.CipherSuites() {
		suites = append(suites, s.ID)
	}
	// Old servers must be readable. No data is sent over the connection.
	for _, s := range tls.InsecureCipherSuites() {
		suites = append(suites, s.ID)
	}
	return &tls.Config{
		ServerName:   host,
		MinVersion:   tls.VersionTLS10,
		CipherSuites: suites,
		// Invalid certificates must be readable. validate checks them later.
		InsecureSkipVerify:     true,
		SessionTicketsDisabled: true,
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			*clientCertRequested = true
			return &tls.Certificate{}, nil
		},
	}
}

func chainSize(chain []*x509.Certificate) int {
	var size int
	for _, cert := range chain {
		size += len(cert.Raw)
	}
	return size
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	netErr, ok := errors.AsType[net.Error](err)
	return ok && netErr.Timeout()
}

func connectFailure(err error) attempt {
	switch {
	case isTimeout(err):
		return attempt{status: StatusTimeout, reason: "connect_timeout"}
	case errors.Is(err, syscall.ECONNREFUSED):
		return attempt{status: StatusConnectFailed, reason: "connection_refused", reached: true}
	case errors.Is(err, syscall.ECONNRESET):
		return attempt{status: StatusConnectFailed, reason: "connection_reset", reached: true}
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return attempt{status: StatusConnectFailed, reason: "unreachable"}
	default:
		// What remains is local, such as running out of sockets.
		return attempt{status: StatusNotTested, reason: "probe_error"}
	}
}

// handshakeFailure returns a reason code. It never returns the error text,
// which can hold content chosen by the server.
func handshakeFailure(err error) string {
	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return "not_tls"
	}
	// crypto/tls has no exported type for an alert received from the server.
	if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "remote error" {
		alert := strings.TrimPrefix(opErr.Err.Error(), "tls: ")
		return "alert_" + strings.ReplaceAll(alert, " ", "_")
	}
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "connection_closed"
	case strings.Contains(err.Error(), "failed to parse certificate"):
		return "certificate_unreadable"
	default:
		return "handshake_error"
	}
}
