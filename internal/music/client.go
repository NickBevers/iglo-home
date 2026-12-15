// Package music talks to iglo-music-player and its library proxy.
package music

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	requestTimeout = 30 * time.Second
	maxJSONBytes   = 16 << 20
)

// Client keeps the player token on requests to the configured player.
type Client struct {
	base  url.URL
	token string
	http  *http.Client
}

func New(address, token string) (*Client, error) {
	return NewWithCA(address, token, "")
}

// NewWithCA optionally trusts a verified private CA or player certificate
// only for this player's HTTPS connection.
func NewWithCA(address, token, caFile string) (*Client, error) {
	base, err := url.Parse(address)
	if err != nil || base.Hostname() == "" || base.User != nil || base.ForceQuery ||
		base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, errors.New("music player address must be an HTTP or HTTPS URL without credentials, a query or a fragment")
	}
	transport := http.DefaultTransport
	standard, ok := transport.(*http.Transport)
	if ok {
		standard = standard.Clone()
		standard.ResponseHeaderTimeout = requestTimeout
		transport = standard
	}
	if caFile != "" {
		if base.Scheme != "https" {
			return nil, errors.New("music player certificate requires an HTTPS address")
		}
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read music player certificate: %w", err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("music player certificate file has no PEM certificate")
		}
		if standard == nil {
			return nil, errors.New("music player certificate requires the standard HTTP transport")
		}
		standard.TLSClientConfig = &tls.Config{RootCAs: roots}
	}
	return &Client{
		base:  *base,
		token: token,
		http: &http.Client{
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// StatusError records an HTTP failure without including request credentials
// or an untrusted response body.
type StatusError int

func (e StatusError) Error() string { return fmt.Sprintf("music player returned HTTP status %d", e) }

// Endpoints and payloads checked against iglo-music revision 3ba1343c768b
// on 2026-12-10. See docs/player-api.md and internal/control in that repository.
func (c *Client) request(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	res, err := c.sendRequest(ctx, method, path, query, body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		res.Body.Close()
		return nil, StatusError(res.StatusCode)
	}
	return res, nil
}

func (c *Client) sendRequest(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	target := c.base
	target.RawPath = strings.TrimSuffix(target.EscapedPath(), "/") + path
	target.Path, _ = url.PathUnescape(target.RawPath)
	target.RawQuery = query.Encode()

	var data io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("could not encode music request")
		}
		data = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), data)
	if err != nil {
		return nil, errors.New("could not make music request")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if method == http.MethodPost {
		req.Header.Set("X-Iglo-Request", "1")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("music player did not answer")
	}
	return res, nil
}

func getJSON[T any](ctx context.Context, c *Client, path string, query url.Values) (T, error) {
	var result T
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := c.request(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return result, err
	}
	defer res.Body.Close()
	if err := json.NewDecoder(io.LimitReader(res.Body, maxJSONBytes)).Decode(&result); err != nil {
		var zero T
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		return zero, errors.New("music player sent invalid data")
	}
	return result, nil
}

func (c *Client) post(ctx context.Context, path string, body any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := c.request(ctx, http.MethodPost, "/api/"+path, nil, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return nil
}
