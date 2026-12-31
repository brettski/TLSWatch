// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	dnsAttemptLimit = time.Second
	dnsRounds       = 3
	// dnsUDPSize avoids fragmented responses. Longer ones arrive over TCP.
	dnsUDPSize = 1232
	maxCNAMEs  = 16
)

// dnsClient queries recursive resolvers. Package net cannot be used because it
// reports a missing name and a name without addresses as the same error.
type dnsClient struct {
	servers []netip.AddrPort
}

// dnsAnswer is a resolver's answer for one record type.
type dnsAnswer struct {
	nameExists bool
	cnames     []string
	addrs      []netip.Addr
}

// newDNSClient reads the resolvers from a file in resolv.conf format.
func newDNSClient(path string) (*dnsClient, error) {
	conf, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading resolver configuration: %w", err)
	}
	var servers []netip.AddrPort
	for line := range strings.Lines(string(conf)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		addr, err := netip.ParseAddr(fields[1])
		if err != nil {
			return nil, fmt.Errorf("reading resolver configuration: %w", err)
		}
		servers = append(servers, netip.AddrPortFrom(addr, 53))
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("no nameserver in %s", path)
	}
	return &dnsClient{servers: servers}, nil
}

// lookup asks each resolver in turn until one gives a usable answer. A missing
// name is an answer, not an error.
func (c *dnsClient) lookup(ctx context.Context, host string, qtype dnsmessage.Type) (dnsAnswer, error) {
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return dnsAnswer{}, fmt.Errorf("encoding %q: %w", host, err)
	}
	question := dnsmessage.Question{Name: name, Type: qtype, Class: dnsmessage.ClassINET}

	var lastErr error
	for range dnsRounds {
		for _, server := range c.servers {
			answer, err := exchange(ctx, server, question)
			if err == nil {
				return answer, nil
			}
			lastErr = fmt.Errorf("querying %s: %w", server, err)
			if ctx.Err() != nil {
				return dnsAnswer{}, lastErr
			}
		}
	}
	return dnsAnswer{}, lastErr
}

func exchange(ctx context.Context, server netip.AddrPort, question dnsmessage.Question) (dnsAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, dnsAttemptLimit)
	defer cancel()

	var idBytes [2]byte
	rand.Read(idBytes[:]) // never returns an error
	id := binary.BigEndian.Uint16(idBytes[:])
	query, err := packQuery(id, question)
	if err != nil {
		return dnsAnswer{}, err
	}

	response, truncated, err := exchangeUDP(ctx, server, id, question, query)
	if err == nil && truncated {
		response, err = exchangeTCP(ctx, server, id, question, query)
	}
	if err != nil {
		return dnsAnswer{}, err
	}
	return parseAnswer(response, question)
}

func packQuery(id uint16, question dnsmessage.Question) ([]byte, error) {
	var opt dnsmessage.ResourceHeader
	if err := opt.SetEDNS0(dnsUDPSize, dnsmessage.RCodeSuccess, false); err != nil {
		return nil, err
	}
	query := dnsmessage.Message{
		Header:      dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions:   []dnsmessage.Question{question},
		Additionals: []dnsmessage.Resource{{Header: opt, Body: &dnsmessage.OPTResource{}}},
	}
	return query.Pack()
}

func dialDNS(ctx context.Context, network string, server netip.AddrPort) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, network, server.String())
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func exchangeUDP(ctx context.Context, server netip.AddrPort, id uint16, question dnsmessage.Question, query []byte) (response []byte, truncated bool, err error) {
	conn, err := dialDNS(ctx, "udp", server)
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()
	if _, err := conn.Write(query); err != nil {
		return nil, false, err
	}
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return nil, false, err
		}
		// Keep waiting after a packet that does not answer this query: it may
		// be forged, and the real answer may still arrive.
		if header, ok := matchResponse(buf[:n], id, question); ok {
			return buf[:n], header.Truncated, nil
		}
	}
}

func exchangeTCP(ctx context.Context, server netip.AddrPort, id uint16, question dnsmessage.Question, query []byte) ([]byte, error) {
	conn, err := dialDNS(ctx, "tcp", server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	framed := binary.BigEndian.AppendUint16(nil, uint16(len(query)))
	if _, err := conn.Write(append(framed, query...)); err != nil {
		return nil, err
	}
	var length [2]byte
	if _, err := io.ReadFull(conn, length[:]); err != nil {
		return nil, err
	}
	response := make([]byte, binary.BigEndian.Uint16(length[:]))
	if _, err := io.ReadFull(conn, response); err != nil {
		return nil, err
	}
	if _, ok := matchResponse(response, id, question); !ok {
		return nil, errors.New("response does not match the query")
	}
	return response, nil
}

func matchResponse(msg []byte, id uint16, question dnsmessage.Question) (dnsmessage.Header, bool) {
	var p dnsmessage.Parser
	header, err := p.Start(msg)
	if err != nil || !header.Response || header.ID != id {
		return dnsmessage.Header{}, false
	}
	got, err := p.Question()
	if err != nil || got.Type != question.Type || got.Class != question.Class ||
		!strings.EqualFold(got.Name.String(), question.Name.String()) {
		return dnsmessage.Header{}, false
	}
	return header, true
}

func parseAnswer(msg []byte, question dnsmessage.Question) (dnsAnswer, error) {
	var p dnsmessage.Parser
	header, err := p.Start(msg)
	if err != nil {
		return dnsAnswer{}, err
	}
	if header.RCode != dnsmessage.RCodeSuccess && header.RCode != dnsmessage.RCodeNameError {
		return dnsAnswer{}, fmt.Errorf("resolver returned %v", header.RCode)
	}
	if err := p.SkipAllQuestions(); err != nil {
		return dnsAnswer{}, err
	}

	targets := map[string]string{}
	addrs := map[string][]netip.Addr{}
	for {
		rh, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			break
		}
		if err != nil {
			return dnsAnswer{}, err
		}
		owner := canonicalName(rh.Name)
		switch {
		case rh.Type == dnsmessage.TypeCNAME:
			r, err := p.CNAMEResource()
			if err != nil {
				return dnsAnswer{}, err
			}
			targets[owner] = canonicalName(r.CNAME)
		case rh.Type == dnsmessage.TypeA && question.Type == dnsmessage.TypeA:
			r, err := p.AResource()
			if err != nil {
				return dnsAnswer{}, err
			}
			addrs[owner] = append(addrs[owner], netip.AddrFrom4(r.A))
		case rh.Type == dnsmessage.TypeAAAA && question.Type == dnsmessage.TypeAAAA:
			r, err := p.AAAAResource()
			if err != nil {
				return dnsAnswer{}, err
			}
			addrs[owner] = append(addrs[owner], netip.AddrFrom16(r.AAAA))
		default:
			if err := p.SkipAnswer(); err != nil {
				return dnsAnswer{}, err
			}
		}
	}

	// Follow the path from the name that was asked for, so that unrelated
	// records in the answer are ignored.
	answer := dnsAnswer{nameExists: header.RCode == dnsmessage.RCodeSuccess}
	name := canonicalName(question.Name)
	for {
		target, ok := targets[name]
		if !ok {
			break
		}
		if len(answer.cnames) == maxCNAMEs {
			return dnsAnswer{}, fmt.Errorf("more than %d CNAME records in a row", maxCNAMEs)
		}
		delete(targets, name) // ends a CNAME loop
		answer.cnames = append(answer.cnames, target)
		name = target
	}
	answer.addrs = addrs[name]
	return answer, nil
}

func canonicalName(name dnsmessage.Name) string {
	return strings.ToLower(strings.TrimSuffix(name.String(), "."))
}
