// Package discovery resolves configured local hostnames for Iglo Home.
package discovery

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"
)

const (
	mdnsPort     = 5353
	attempts     = 2
	attemptDelay = time.Second
)

var mdnsGroup = netip.MustParseAddrPort("224.0.0.251:5353")

// LookupIPv4 resolves a configured .local hostname on the active IPv4
// multicast route. It sends a one-shot query for that exact name.
// RFC 6762 §§5.1, 6.7 and 11 checked 2026-12-10. Iglo-OS 9d3f5a5
// publishes app names as address records in deploy/iglo-mdns.
func LookupIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	name := strings.TrimSuffix(host, ".")
	wire, ok := encodeName(name)
	if !ok || !isLocal(name) {
		return nil, &net.DNSError{Err: "expected a .local hostname", Name: host}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	source, prefixes, err := multicastSource()
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(source, 0)))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// The legacy unicast reply is sent to our ephemeral port. The one
	// reserved port signals a full multicast querier to the responder.
	if conn.LocalAddr().(*net.UDPAddr).Port == mdnsPort {
		return nil, errors.New("mDNS could not select an ephemeral port")
	}
	return queryLocal(ctx, conn, mdnsGroup, mdnsPort, wire, prefixes, host)
}

func isLocal(host string) bool {
	host = strings.TrimSuffix(host, ".")
	return len(host) > len(".local") && strings.EqualFold(host[len(host)-len(".local"):], ".local")
}

func multicastSource() (netip.Addr, []netip.Prefix, error) {
	// Connecting a UDP socket selects the route without sending a packet.
	route, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(mdnsGroup))
	if err != nil {
		return netip.Addr{}, nil, err
	}
	source := route.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	_ = route.Close()
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return netip.Addr{}, nil, err
	}
	var prefixes []netip.Prefix
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		if err == nil && prefix.Addr() == source && !source.IsLoopback() {
			prefixes = append(prefixes, prefix.Masked())
		}
	}
	if len(prefixes) == 0 {
		return netip.Addr{}, nil, errors.New("mDNS needs a local IPv4 interface")
	}
	return source, prefixes, nil
}

func queryLocal(ctx context.Context, conn *net.UDPConn, target netip.AddrPort, replyPort uint16, wire []byte, prefixes []netip.Prefix, host string) ([]netip.Addr, error) {
	// Close the socket on cancellation even if there is no caller deadline.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	var randomID [2]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return nil, err
	}
	id := binary.BigEndian.Uint16(randomID[:])
	query := makeQuery(id, wire)
	var reply [legacyDNSLimit + 1]byte
	for range attempts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(attemptDelay)
		if earlier, ok := ctx.Deadline(); ok && earlier.Before(deadline) {
			deadline = earlier
		}
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, contextOrError(ctx, err)
		}
		if _, err := conn.WriteToUDPAddrPort(query, target); err != nil {
			return nil, contextOrError(ctx, err)
		}
		for {
			n, from, err := conn.ReadFromUDPAddrPort(reply[:])
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
					break
				}
				return nil, err
			}
			if from.Port() != replyPort || !onLocalSubnet(from.Addr().Unmap(), prefixes) {
				continue
			}
			if addrs := parseReply(reply[:n], id, wire); len(addrs) > 0 {
				return addrs, nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, &net.DNSError{Err: "no answer on the local network", Name: host, IsTimeout: true}
}

func onLocalSubnet(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func contextOrError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
