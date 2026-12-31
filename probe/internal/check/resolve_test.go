// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// dnsReply describes how the test resolver answers one record type.
type dnsReply struct {
	rcode    dnsmessage.RCode
	answers  []dnsmessage.Resource
	truncate bool                      // over UDP, so that the client must use TCP
	forge    func(*dnsmessage.Message) // changes a packet sent before the real one
	silent   bool
}

func record(owner string, body dnsmessage.ResourceBody) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(owner), Class: dnsmessage.ClassINET, TTL: 60},
		Body:   body,
	}
}

func a(owner, ip string) dnsmessage.Resource {
	return record(owner, &dnsmessage.AResource{A: netip.MustParseAddr(ip).As4()})
}

func aaaa(owner, ip string) dnsmessage.Resource {
	return record(owner, &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr(ip).As16()})
}

func cname(owner, target string) dnsmessage.Resource {
	return record(owner, &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(target)})
}

// startResolver serves the replies over UDP and TCP on one loopback port.
func startResolver(t *testing.T, replies map[dnsmessage.Type]dnsReply) netip.AddrPort {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	udp, err := net.ListenPacket("udp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { udp.Close() })

	respond := func(query []byte, overUDP bool, send func([]byte)) {
		var msg dnsmessage.Message
		if err := msg.Unpack(query); err != nil {
			t.Errorf("resolver received a bad query: %v", err)
			return
		}
		reply := replies[msg.Questions[0].Type]
		if reply.silent {
			return
		}
		msg.Header.Response = true
		msg.Header.RCode = reply.rcode
		msg.Additionals = nil
		if reply.forge != nil {
			forged := msg
			forged.Questions = slices.Clone(msg.Questions)
			forged.Answers = []dnsmessage.Resource{a(testHost+".", "8.6.6.6")}
			reply.forge(&forged)
			send(pack(t, forged))
		}
		if reply.truncate && overUDP {
			msg.Header.Truncated = true
		} else {
			msg.Answers = slices.Clone(reply.answers) // Pack writes to it
		}
		send(pack(t, msg))
	}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := udp.ReadFrom(buf)
			if err != nil {
				return
			}
			respond(buf[:n], true, func(b []byte) { udp.WriteTo(b, from) })
		}
	}()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var length [2]byte
			io.ReadFull(conn, length[:])
			query := make([]byte, binary.BigEndian.Uint16(length[:]))
			io.ReadFull(conn, query)
			respond(query, false, func(b []byte) {
				conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...))
			})
			conn.Close()
		}
	}()
	return netip.MustParseAddrPort(ln.Addr().String())
}

func pack(t *testing.T, msg dnsmessage.Message) []byte {
	b, err := msg.Pack()
	if err != nil {
		t.Errorf("packing response: %v", err)
	}
	return b
}

func TestResolve(t *testing.T) {
	const host = testHost + "."
	var (
		oneA     = dnsReply{answers: []dnsmessage.Resource{a(host, "8.0.0.1")}}
		oneAAAA  = dnsReply{answers: []dnsmessage.Resource{aaaa(host, "2600::1")}}
		empty    = dnsReply{}
		missing  = dnsReply{rcode: dnsmessage.RCodeNameError}
		servfail = dnsReply{rcode: dnsmessage.RCodeServerFailure}
	)
	path := func(records int) (answers []dnsmessage.Resource, targets []string) {
		owner := host
		for i := range records {
			target := fmt.Sprintf("%d.net", i)
			answers = append(answers, cname(owner, target+"."))
			targets = append(targets, target)
			owner = target + "."
		}
		return append(answers, a(owner, "8.0.0.1")), targets
	}
	longestPath, longestTargets := path(16)
	tooLongPath, _ := path(17)
	tests := []struct {
		name       string
		a, aaaa    dnsReply
		wantStatus DNSStatus
		wantFailed []string
		wantCNAMEs []string
		wantAddrs  []string
	}{
		{name: "both found", a: oneA, aaaa: oneAAAA, wantStatus: DNSOK, wantAddrs: []string{"8.0.0.1", "2600::1"}},
		{name: "IPv4 only", a: oneA, aaaa: empty, wantStatus: DNSOK, wantAddrs: []string{"8.0.0.1"}},
		{
			name: "AAAA fails", a: oneA, aaaa: servfail,
			wantStatus: DNSPartial, wantFailed: []string{"AAAA"}, wantAddrs: []string{"8.0.0.1"},
		},
		{
			name: "A times out", a: dnsReply{silent: true}, aaaa: oneAAAA,
			wantStatus: DNSPartial, wantFailed: []string{"A"}, wantAddrs: []string{"2600::1"},
		},
		{name: "missing name", a: missing, aaaa: missing, wantStatus: DNSNameNotFound},
		{name: "no addresses", a: empty, aaaa: empty, wantStatus: DNSNoAddresses},
		{name: "one missing, one without addresses", a: missing, aaaa: empty, wantStatus: DNSNoAddresses},
		{name: "both fail", a: servfail, aaaa: servfail, wantStatus: DNSLookupFailed, wantFailed: []string{"A", "AAAA"}},
		// The name may exist: some servers wrongly deny a name that has only
		// the other record type.
		{name: "one missing, one failed", a: servfail, aaaa: missing, wantStatus: DNSLookupFailed, wantFailed: []string{"A"}},
		{
			name: "CNAME path",
			a: dnsReply{answers: []dnsmessage.Resource{
				a("edge.cdn.net.", "8.0.0.1"),
				a("unrelated.net.", "8.6.6.6"),
				cname("Alias.CDN.net.", "edge.cdn.net."),
				cname(host, "alias.cdn.NET."),
			}},
			wantStatus: DNSOK, wantCNAMEs: []string{"alias.cdn.net", "edge.cdn.net"}, wantAddrs: []string{"8.0.0.1"},
		},
		{
			name: "CNAME loop",
			a: dnsReply{answers: []dnsmessage.Resource{
				cname(host, "loop.net."), cname("loop.net.", host),
			}},
			wantStatus: DNSNoAddresses, wantCNAMEs: []string{"loop.net", testHost},
		},
		{
			name:       "longest CNAME path",
			a:          dnsReply{answers: longestPath},
			wantStatus: DNSOK, wantCNAMEs: longestTargets, wantAddrs: []string{"8.0.0.1"},
		},
		{
			name:       "CNAME path over the limit",
			a:          dnsReply{answers: tooLongPath},
			wantStatus: DNSLookupFailed, wantFailed: []string{"A"},
		},
		{
			name:       "long answer over TCP",
			a:          dnsReply{answers: oneA.answers, truncate: true},
			wantStatus: DNSOK, wantAddrs: []string{"8.0.0.1"},
		},
		{
			name:       "response with another ID",
			a:          dnsReply{answers: oneA.answers, forge: func(m *dnsmessage.Message) { m.ID++ }},
			wantStatus: DNSOK, wantAddrs: []string{"8.0.0.1"},
		},
		{
			name: "response to another question",
			a: dnsReply{answers: oneA.answers, forge: func(m *dnsmessage.Message) {
				m.Questions[0].Name = dnsmessage.MustNewName("other.net.")
			}},
			wantStatus: DNSOK, wantAddrs: []string{"8.0.0.1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &dnsClient{servers: []netip.AddrPort{startResolver(t, map[dnsmessage.Type]dnsReply{
				dnsmessage.TypeA: tt.a, dnsmessage.TypeAAAA: tt.aaaa,
			})}}
			got, addrs := resolve(t.Context(), client.lookup, testHost)
			var gotAddrs []string
			for _, addr := range addrs {
				gotAddrs = append(gotAddrs, addr.String())
			}
			if got.Status != tt.wantStatus || !slices.Equal(got.FailedLookups, tt.wantFailed) ||
				!slices.Equal(got.CNAMEs, tt.wantCNAMEs) || !slices.Equal(gotAddrs, tt.wantAddrs) {
				t.Errorf("resolve = %+v, %v, want %s, failed %v, cnames %v, %v",
					got, gotAddrs, tt.wantStatus, tt.wantFailed, tt.wantCNAMEs, tt.wantAddrs)
			}
		})
	}
}

func TestNewDNSClientReadsConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resolv.conf")
	conf := "# comment\nsearch corp.example\nnameserver 192.0.2.1\noptions ndots:5\nnameserver 2001:db8::1\n"
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := newDNSClient(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.AddrPort{netip.MustParseAddrPort("192.0.2.1:53"), netip.MustParseAddrPort("[2001:db8::1]:53")}
	if !slices.Equal(client.servers, want) {
		t.Errorf("servers = %v, want %v", client.servers, want)
	}
}

func TestLookupTriesNextResolver(t *testing.T) {
	broken := startResolver(t, map[dnsmessage.Type]dnsReply{dnsmessage.TypeA: {rcode: dnsmessage.RCodeRefused}})
	working := startResolver(t, map[dnsmessage.Type]dnsReply{
		dnsmessage.TypeA: {answers: []dnsmessage.Resource{a(testHost+".", "8.0.0.1")}},
	})
	client := &dnsClient{servers: []netip.AddrPort{broken, working}}
	got, err := client.lookup(t.Context(), testHost, dnsmessage.TypeA)
	if err != nil || len(got.addrs) != 1 {
		t.Errorf("lookup = %+v, %v, want one address", got, err)
	}
}

func TestResolveCapsAddresses(t *testing.T) {
	var ipv4, ipv6 []string
	for i := range 20 {
		ipv4 = append(ipv4, netip.AddrFrom4([4]byte{8, 0, 0, byte(i + 1)}).String())
	}
	ipv6 = []string{"2600::1", "2600::2"}
	// A repeated record is one address.
	lookup := staticDNS(append(append(ipv4, ipv6...), ipv4[0])...)

	got, addrs := resolve(t.Context(), lookup, testHost)
	if got.AddressesFound != 22 || got.AddressesSkipped != 6 || len(addrs) != 16 {
		t.Errorf("found, skipped, selected = %d, %d, %d, want 22, 6, 16", got.AddressesFound, got.AddressesSkipped, len(addrs))
	}
	for _, ip := range ipv6 {
		if !slices.Contains(addrs, netip.MustParseAddr(ip)) {
			t.Errorf("selected %v, want %s included", addrs, ip)
		}
	}
}
