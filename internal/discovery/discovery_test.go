package discovery

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
)

const jellyfinHost = "jellyfin.iglo.local"

func reply(query []byte, owner []byte, ip [4]byte) []byte {
	packet := append([]byte(nil), query...)
	binary.BigEndian.PutUint16(packet[2:], 0x8400)
	binary.BigEndian.PutUint16(packet[6:], 1)
	packet = append(packet, owner...)
	packet = append(packet, 0, 1, 0, 1, 0, 0, 0, 10, 0, 4)
	return append(packet, ip[:]...)
}

func TestParseLegacyReply(t *testing.T) {
	name, _ := encodeName(jellyfinHost)
	const id = 0xcafe
	query := makeQuery(id, name)
	// The answer repeats the first label and points to the question's suffix.
	owner := append([]byte("\x08Jellyfin"), 0xc0, dnsHeaderLen+9)
	packet := reply(query, owner, [4]byte{192, 168, 7, 42})
	if got := parseReply(packet, id, name); !reflect.DeepEqual(got, []netip.Addr{netip.MustParseAddr("192.168.7.42")}) {
		t.Fatalf("parseReply = %v", got)
	}
	bad := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"wrong transaction ID", func(p []byte) []byte { p[0]++; return p }},
		{"query", func(p []byte) []byte { p[2] &= 0x7f; return p }},
		{"truncation flag", func(p []byte) []byte { p[2] |= 0x02; return p }},
		{"unrelated question", func(p []byte) []byte { p[dnsHeaderLen+1] = 'x'; return p }},
		{"unrelated answer", func(p []byte) []byte { p[len(query)+1] = 'x'; return p }},
		{"self pointer", func(p []byte) []byte { p[len(query)+10] = byte(len(query) + 9); return p }},
		{"pointer to DNS header", func(p []byte) []byte { p[len(query)+10] = 0; return p }},
		{"data missing", func(p []byte) []byte { return p[:len(p)-1] }},
		{"excessive answer count", func(p []byte) []byte { p[6] = 0xff; return p }},
		{"record only in additional section", func(p []byte) []byte { p[7] = 0; p[11] = 1; return p }},
		{"zero TTL", func(p []byte) []byte { p[len(p)-7] = 0; return p }},
		{"multicast answer", func(p []byte) []byte { p[len(p)-4] = 224; return p }},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.mutate(append([]byte(nil), packet...))
			if got := parseReply(p, id, name); len(got) > 0 {
				t.Fatalf("unexpected answer %v", got)
			}
		})
	}
}

func FuzzParseLegacyReply(f *testing.F) {
	name, _ := encodeName(jellyfinHost)
	const id = 0xcafe
	f.Add(reply(makeQuery(id, name), []byte{0xc0, dnsHeaderLen}, [4]byte{192, 168, 7, 42}))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, addr := range parseReply(data, id, name) {
			if !addr.Is4() {
				t.Fatalf("unexpected address %v", addr)
			}
		}
	})
}

func TestLookupRequiresValidLocalName(t *testing.T) {
	for _, host := range []string{"", "iglo.example.com", "192.168.1.1", "one..iglo.local", "https://iglo.local", "é.iglo.local", strings.Repeat("a", 64) + ".local"} {
		_, err := LookupIPv4(t.Context(), host)
		var invalid *net.DNSError
		if !errors.As(err, &invalid) || invalid.Name != host {
			t.Fatalf("LookupIPv4(%q) error = %v", host, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LookupIPv4(ctx, "Jellyfin.IGLO.LOCAL."); !errors.Is(err, context.Canceled) {
		t.Fatalf("valid name with cancelled context: %v", err)
	}
}

func loopbackUDP(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestQueryLocal(t *testing.T) {
	server, client, wrong := loopbackUDP(t), loopbackUDP(t), loopbackUDP(t)
	target := server.LocalAddr().(*net.UDPAddr).AddrPort()
	name, _ := encodeName(jellyfinHost)
	prefixes := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	type result struct {
		addrs []netip.Addr
		err   error
	}
	results := make(chan result, 1)
	go func() {
		addrs, err := queryLocal(ctx, client, target, target.Port(), name, prefixes, jellyfinHost)
		results <- result{addrs, err}
	}()
	var query [legacyDNSLimit]byte
	n, from, err := server.ReadFromUDPAddrPort(query[:])
	if err != nil {
		t.Fatal(err)
	}
	packet := reply(query[:n], []byte{0xc0, dnsHeaderLen}, [4]byte{192, 168, 7, 43})
	if _, err := wrong.WriteToUDPAddrPort(packet, from); err != nil {
		t.Fatal(err)
	}
	packet[len(packet)-1] = 42
	if _, err := server.WriteToUDPAddrPort(packet, from); err != nil {
		t.Fatal(err)
	}
	got := <-results
	if got.err != nil || !reflect.DeepEqual(got.addrs, []netip.Addr{netip.MustParseAddr("192.168.7.42")}) {
		t.Fatalf("queryLocal = %v, %v", got.addrs, got.err)
	}
}

func TestQueryLocalCancellation(t *testing.T) {
	server, client := loopbackUDP(t), loopbackUDP(t)
	target := server.LocalAddr().(*net.UDPAddr).AddrPort()
	name, _ := encodeName(jellyfinHost)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := queryLocal(ctx, client, target, target.Port(), name, nil, jellyfinHost)
		result <- err
	}()
	var query [legacyDNSLimit]byte
	if _, _, err := server.ReadFromUDPAddrPort(query[:]); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queryLocal error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("mDNS read did not stop when canceled")
	}
}

func TestDialerPreservesTLSHostnameVerification(t *testing.T) {
	sni := make(chan string, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	server.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		sni <- hello.ServerName
		return nil, nil
	}}
	server.StartTLS()
	defer server.Close()
	transport := server.Client().Transport.(*http.Transport).Clone()
	defer transport.CloseIdleConnections()
	dialer := &Dialer{}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return dialer.dial(ctx, network, address, func(_ context.Context, host string) ([]netip.Addr, error) {
			if host != jellyfinHost {
				return nil, errors.New("unexpected lookup name")
			}
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		})
	}
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	_, err := client.Get(strings.Replace(server.URL, "127.0.0.1", jellyfinHost, 1))
	var hostname x509.HostnameError
	if !errors.As(err, &hostname) || hostname.Host != jellyfinHost {
		t.Fatalf("TLS verification error = %v", err)
	}
	if got := <-sni; got != jellyfinHost {
		t.Fatalf("server name = %q", got)
	}
	r, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("direct IP connection = %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("direct IP status = %v", r.StatusCode)
	}
}
