// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"errors"
	"net"
)

// A certificate can take 70 times its size in memory once crypto/tls has parsed
// it, and a server can then stall with it. These limits bound that memory, and
// the CPU time, for all checks in the process together. Handshakes
// under freeHandshakeBytes never wait.
const (
	freeHandshakeBytes = 6 << 10
	// maxHandshakeBytes leaves room beside the longest chain for the other
	// messages, such as the list of issuers in a request for a certificate.
	maxHandshakeBytes  = maxChainBytes + 60<<10
	maxLargeHandshakes = 8
	// maxLargeForOneCheck keeps places free for other checks while the servers
	// of one check stall.
	maxLargeForOneCheck = 2
)

// largeHandshakes holds one entry for each handshake over freeHandshakeBytes.
var largeHandshakes = make(chan struct{}, maxLargeHandshakes)

var errHandshakeTooLarge = errors.New("handshake exceeds the size limit")

// meteredConn limits what a server can send during the handshake.
type meteredConn struct {
	net.Conn
	ctx   context.Context // ends a wait
	meter *meter
}

// meter counts the bytes of one handshake. Its place among the large ones lasts
// until release, so that it covers the evaluation of the certificates.
type meter struct {
	share  chan struct{} // one entry for each large handshake of this check
	read   int
	large  bool
	waited bool // the probe was too busy to read on at once
}

func (m *meter) release() {
	if m.large {
		<-largeHandshakes
		<-m.share
		m.large = false
	}
}

func (c *meteredConn) Read(p []byte) (int, error) {
	if c.meter.read >= freeHandshakeBytes && !c.meter.large {
		if err := c.meter.acquire(c.ctx); err != nil {
			return 0, err
		}
	}
	limit := freeHandshakeBytes
	if c.meter.large {
		limit = maxHandshakeBytes
	}
	if c.meter.read >= limit {
		return 0, errHandshakeTooLarge
	}
	n, err := c.Conn.Read(p[:min(len(p), limit-c.meter.read)])
	c.meter.read += n
	return n, err
}

func (m *meter) acquire(ctx context.Context) error {
	if err := m.enter(ctx, m.share); err != nil {
		return err
	}
	if err := m.enter(ctx, largeHandshakes); err != nil {
		<-m.share
		return err
	}
	m.large = true
	return nil
}

func (m *meter) enter(ctx context.Context, places chan struct{}) error {
	select {
	case places <- struct{}{}:
		return nil
	default:
	}
	m.waited = true
	select {
	case places <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
