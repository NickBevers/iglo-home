// Package jellyfin connects the TV shell to a Jellyfin server.
package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/discovery"
)

const maxResponse = 16 << 20

// Client reads the Jellyfin v12.4 API checked on 2026-12-10. Iglo-OS installs
// Jellyfin from its APT repository. ServerVersion reports the installed version.
type Client struct {
	base    *url.URL
	http    *http.Client
	device  string
	version string
	token   string
	userID  string
}

func New(rawURL, deviceID, version string) (*Client, error) {
	base, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || base.Hostname() == "" || (base.Scheme != "http" && base.Scheme != "https") ||
		base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.ForceQuery {
		return nil, errors.New("Jellyfin needs an HTTP or HTTPS server address")
	}
	if deviceID == "" {
		return nil, errors.New("Jellyfin needs a device ID")
	}
	base.Path = strings.TrimRight(base.Path, "/")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.HasSuffix(strings.ToLower(strings.TrimSuffix(base.Hostname(), ".")), ".local") {
		transport.Proxy = nil
		transport.DialContext = (&discovery.Dialer{}).DialContext
	}
	return &Client{
		base: base, device: deviceID, version: version,
		http: &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) ServerVersion(ctx context.Context) (string, error) {
	var info struct{ Version string }
	err := c.json(ctx, http.MethodGet, "/System/Info/Public", nil, nil, &info)
	return info.Version, err
}

func (c *Client) Authenticated(session Session) (*Client, error) {
	if session.Server != c.base.String() || session.DeviceID != c.device ||
		!validSegment(session.UserID) || !validSegment(session.Token) {
		return nil, errors.New("Jellyfin sign in is missing or belongs to a different server")
	}
	result := *c
	result.userID, result.token = session.UserID, session.Token
	return &result, nil
}

type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("Jellyfin returned HTTP %d", e.Code) }

func (c *Client) headers() http.Header {
	value := fmt.Sprintf("MediaBrowser Client=%q, Device=%q, DeviceId=%q, Version=%q", "Iglo Home", "Iglo Home", c.device, c.version)
	if c.token != "" {
		value += fmt.Sprintf(", Token=%q", c.token)
	}
	return http.Header{"Authorization": {value}}
}

func (c *Client) endpoint(path string, query url.Values) string {
	address := c.base.JoinPath(path)
	address.RawQuery = query.Encode()
	return address.String()
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.endpoint(path, query), body)
	if err != nil {
		return nil, errors.New("could not prepare Jellyfin request")
	}
	request.Header = c.headers()
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("could not reach Jellyfin")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		return nil, &StatusError{Code: response.StatusCode}
	}
	return response, nil
}

func (c *Client) json(ctx context.Context, method, path string, query url.Values, value, result any) error {
	var body io.Reader
	if value != nil {
		data, err := json.Marshal(value)
		if err != nil {
			return errors.New("could not encode Jellyfin request")
		}
		body = bytes.NewReader(data)
	}
	response, err := c.request(ctx, method, path, query, body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if result != nil {
		if err := json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(result); err != nil {
			return errors.New("could not read Jellyfin response")
		}
	}
	return nil
}

func validSegment(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
