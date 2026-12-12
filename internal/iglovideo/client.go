// Package iglovideo is the client of the Iglo Video API v1 from Iglo-OS.
// The contract is docs/video/api-v1.md in Iglo-OS, read on branch
// feat-video-slice (PR #158) on 2026-12-11.
package iglovideo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/video"
)

const (
	maxResponse = 4 << 20
	apiBase     = "/api/v1"
)

// Options configure one Iglo Video service.
type Options struct {
	// Address is the service IP and port, like 192.168.1.30:8791.
	Address string
	// ServerName is the TLS and HTTP name, video.iglo.local by default.
	ServerName string
	// RootFile is the Iglo root CA in PEM. It must match RootSHA256.
	RootFile string
	// TrustPath is where the verified root is written for mpv, mode 0600.
	// The default is iglo-video-root.pem beside SessionPath.
	TrustPath string
	// RootSHA256 is the SHA-256 of the root certificate in hex. Colons
	// and case do not matter.
	RootSHA256 string
	// SessionPath is where the device credential is saved, mode 0600.
	SessionPath string
	DeviceLabel string
}

// Client talks to one Iglo Video service over HTTPS with a pinned root.
type Client struct {
	opts        Options
	base        *url.URL
	origin      *url.URL
	fingerprint string
	http        *http.Client

	mu         sync.Mutex
	token      string
	cache      map[string]cached
	order      []string
	cached     int
	probes     map[probeKey]probeVerdict
	probeOrder []probeKey
	libraries  []video.Library
	scope      string
}

type cached struct {
	etag string
	body []byte
}

// cacheBudget bounds the bytes the ETag cache keeps. A body larger than
// the budget is not cached.
const cacheBudget = 8 << 20

// New checks the root against its fingerprint before any request.
func New(opts Options) (*Client, error) {
	if opts.ServerName == "" {
		opts.ServerName = "video.iglo.local"
	}
	if opts.DeviceLabel == "" {
		opts.DeviceLabel = "Iglo Home TV"
	}
	host, port, err := net.SplitHostPort(opts.Address)
	if err != nil || net.ParseIP(host) == nil || port == "" {
		return nil, errors.New("Iglo Video needs an IP address and port, like 192.168.1.30:8791")
	}
	if strings.ContainsAny(opts.ServerName, "/:@ ") {
		return nil, errors.New("Iglo Video needs a plain server name")
	}
	if opts.SessionPath == "" {
		return nil, errors.New("Iglo Video needs a session path")
	}
	root, fingerprint, err := loadRoot(opts.RootFile, opts.RootSHA256)
	if err != nil {
		return nil, err
	}
	if opts.TrustPath == "" {
		opts.TrustPath = filepath.Join(filepath.Dir(opts.SessionPath), "iglo-video-root.pem")
	}
	// mpv reads the root by path. Give it the bytes that matched the
	// fingerprint, so a later change to the configured file can't widen
	// what mpv trusts.
	verified := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root.Raw})
	if err := writePrivate(opts.TrustPath, verified); err != nil {
		return nil, fmt.Errorf("could not save the verified Iglo root: %w", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	address := opts.Address
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			// Always dial the configured IP. The URL keeps the server
			// name, so SNI and Host carry it.
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, address)
		},
		TLSClientConfig:     &tls.Config{RootCAs: pool, ServerName: opts.ServerName, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 5 * time.Second,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        4,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Client{
		opts:        opts,
		base:        &url.URL{Scheme: "https", Host: net.JoinHostPort(opts.ServerName, port), Path: apiBase},
		origin:      &url.URL{Scheme: "https", Host: net.JoinHostPort(host, port)},
		fingerprint: fingerprint,
		http: &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		cache: make(map[string]cached),
	}, nil
}

func loadRoot(path, expected string) (*x509.Certificate, string, error) {
	want := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(expected), ":", ""))
	if len(want) != 64 {
		return nil, "", errors.New("Iglo Video needs the root SHA-256 fingerprint as 64 hex digits")
	}
	if _, err := hex.DecodeString(want); err != nil {
		return nil, "", errors.New("Iglo Video root fingerprint is not hex")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", errors.New("could not read the Iglo root CA file")
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, "", errors.New("the Iglo root CA file must hold one PEM certificate")
	}
	sum := sha256.Sum256(block.Bytes)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return nil, "", errors.New("the Iglo root CA does not match the configured fingerprint")
	}
	root, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !root.IsCA {
		return nil, "", errors.New("the Iglo root CA file does not hold a CA certificate")
	}
	return root, got, nil
}

// Server identifies the service a saved credential belongs to.
func (c *Client) Server() string {
	return c.opts.Address + " " + c.opts.ServerName + " " + c.fingerprint
}

// RootFile is the verified copy of the pinned root that mpv trusts.
func (c *Client) RootFile() string { return c.opts.TrustPath }

// writePrivate replaces a 0600 file atomically when its content changed.
func writePrivate(path string, data []byte) error {
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, data) {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm() == 0600 {
			return nil
		}
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".iglo-video-root-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	err = errors.Join(file.Sync(), file.Close())
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// Error is the v1 error envelope. Message is safe to show.
type Error struct {
	Status  int
	Code    string
	Message string
	Reason  string
	State   string
	// Retry comes from the Retry-After header of rate_limited.
	Retry time.Duration
}

// RetryAfter satisfies video.RetryAfter.
func (e *Error) RetryAfter() time.Duration { return e.Retry }

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("Iglo Video returned HTTP %d", e.Status)
}

// Is maps the contract's states to the screens' states.
func (e *Error) Is(target error) bool {
	switch target {
	case video.ErrSignedOut:
		switch e.Code {
		case "unauthorized", "device_revoked", "pairing_not_found", "pairing_expired", "pairing_conflict":
			return true
		}
		return e.State == "signed_out"
	case video.ErrUnavailable:
		return e.Code == "library_unavailable" || e.State == "unavailable"
	case video.ErrSessionClosed:
		return e.Code == "session_closed" || e.Code == "media_changed"
	}
	return false
}

// errUnreachable stands for a network or TLS failure with no response.
var errUnreachable = errors.New("Could not reach Iglo Video.")

func (c *Client) currentToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

// signedOut forgets the credential the service rejected, and the cache
// bound to it.
func (c *Client) signedOut(rejected string) {
	c.mu.Lock()
	if c.token == rejected {
		c.token = ""
	}
	c.clearCache()
	c.mu.Unlock()
	if rejected == "" {
		return
	}
	if saved, err := LoadSession(c.opts.SessionPath); err == nil && saved.Token == rejected {
		_ = os.Remove(c.opts.SessionPath)
	}
}

func (c *Client) clearCache() {
	c.cache = make(map[string]cached)
	c.order = nil
	c.cached = 0
	c.probes = nil
	c.probeOrder = nil
	c.libraries = nil
	c.scope = ""
}

func (c *Client) endpoint(path string, query url.Values) string {
	address := *c.base
	address.Path = apiBase + path
	address.RawQuery = query.Encode()
	return address.String()
}

// do sends one request with the bearer header when signed in. It returns
// the response for 2xx and 304, and an *Error otherwise.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, header http.Header) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("could not encode Iglo Video request")
		}
		reader = bytes.NewReader(data)
	}
	return c.send(ctx, method, c.endpoint(path, query), reader, body != nil, header)
}

func (c *Client) send(ctx context.Context, method, address string, body io.Reader, isJSON bool, header http.Header) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, errors.New("could not prepare Iglo Video request")
	}
	for key, values := range header {
		request.Header[key] = values
	}
	if isJSON {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	token := c.currentToken()
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errUnreachable
	}
	if response.StatusCode == http.StatusNotModified || response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()
	failure := readError(response)
	if failure.Is(video.ErrSignedOut) && token != "" && (failure.Code == "unauthorized" || failure.Code == "device_revoked") {
		c.signedOut(token)
	}
	return nil, failure
}

func readError(response *http.Response) *Error {
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Reason  string `json:"reason"`
		} `json:"error"`
		State string `json:"state"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&envelope)
	failure := &Error{
		Status: response.StatusCode, Code: envelope.Error.Code, Message: envelope.Error.Message,
		Reason: envelope.Error.Reason, State: envelope.State,
	}
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
		failure.Retry = time.Duration(seconds) * time.Second
	}
	if failure.Code == "" {
		// A HEAD response has no body. Its status still tells the states
		// the client acts on.
		switch response.StatusCode {
		case http.StatusUnauthorized:
			failure.Code, failure.State = "unauthorized", "signed_out"
		case http.StatusConflict:
			failure.Code = "session_closed"
		case http.StatusGone:
			failure.Code = "media_changed"
		case http.StatusServiceUnavailable:
			failure.Code = "library_unavailable"
		}
	}
	if failure.Code == "library_unavailable" && failure.Message == "" {
		failure.Message = "Iglo Video cannot read the library right now."
	}
	return failure
}

func (c *Client) post(ctx context.Context, path string, body, result any) error {
	response, err := c.do(ctx, http.MethodPost, path, nil, body, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if result == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(result); err != nil {
		return errors.New("could not read the Iglo Video response")
	}
	return nil
}

// get reads a catalogue route and revalidates it with its ETag.
func (c *Client) get(ctx context.Context, path string, query url.Values, result any) error {
	if c.currentToken() == "" {
		return &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "Pair this TV with Iglo Video first.", State: "signed_out"}
	}
	key := path + "?" + query.Encode()
	c.mu.Lock()
	previous, known := c.cache[key]
	c.mu.Unlock()
	var header http.Header
	if known {
		header = http.Header{"If-None-Match": {previous.etag}}
	}
	response, err := c.do(ctx, http.MethodGet, path, query, nil, header)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data := previous.body
	if response.StatusCode != http.StatusNotModified || !known {
		data, err = io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
		if err != nil || len(data) > maxResponse {
			return errors.New("could not read the Iglo Video response")
		}
		if etag := response.Header.Get("ETag"); etag != "" && response.StatusCode == http.StatusOK {
			c.remember(key, cached{etag: etag, body: data})
		}
	}
	if err := json.Unmarshal(data, result); err != nil {
		return errors.New("could not read the Iglo Video response")
	}
	return nil
}

func (c *Client) remember(key string, entry cached) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if previous, ok := c.cache[key]; ok {
		c.cached -= len(previous.body)
		delete(c.cache, key)
		c.order = slices.DeleteFunc(c.order, func(k string) bool { return k == key })
	}
	if len(entry.body) > cacheBudget {
		return
	}
	c.cache[key] = entry
	c.order = append(c.order, key)
	c.cached += len(entry.body)
	for c.cached > cacheBudget && len(c.order) > 0 {
		oldest := c.order[0]
		c.cached -= len(c.cache[oldest].body)
		delete(c.cache, oldest)
		c.order = c.order[1:]
	}
}
