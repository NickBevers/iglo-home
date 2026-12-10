package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
)

// Dialer discovers .local destinations and otherwise uses ordinary dialing.
// Set DialContext on an HTTP transport to retain the original TLS server name
// and HTTP host while dialing an address returned by mDNS.
type Dialer struct {
	Base net.Dialer
}

func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.dial(ctx, network, address, LookupIPv4)
}

func (d *Dialer) dial(ctx context.Context, network, address string, lookup func(context.Context, string) ([]netip.Addr, error)) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || !isLocal(host) {
		return d.Base.DialContext(ctx, network, address)
	}
	if network != "tcp" && network != "tcp4" {
		return nil, net.UnknownNetworkError(network)
	}
	ips, err := lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, &net.DNSError{Err: "no IPv4 address on the local network", Name: host, IsNotFound: true}
	}
	var failed error
	for _, ip := range ips {
		conn, err := d.Base.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		failed = errors.Join(failed, err)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, failed
}
