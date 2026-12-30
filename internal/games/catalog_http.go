package games

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var (
	ErrTVToken            = errors.New("Check the TV token for games")
	ErrCoverMissing       = errors.New("No game cover is available")
	ErrRecentUnavailable  = errors.New("Recently played is unavailable")
	ErrSessionBusy        = errors.New("A game session is already in use")
	ErrGameMissing        = errors.New("This game is no longer available")
	ErrUnsupportedConsole = errors.New("This console cannot launch games yet")
	ErrCoreMissing        = errors.New("The emulator for this console is missing")
	errCatalogOffline     = errors.New("Cannot reach the games service")
	errCatalogResponse    = errors.New("Invalid reply from the games service")
)

type catalogClient struct {
	base, token string
	client      *http.Client
}

// NewCatalog connects to a single HTTPS origin using the TV's private CA.
func NewCatalog(origin, token, caFile string) (Catalog, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || strings.ContainsAny(origin, "?#") {
		return nil, errors.New("games.url must be an HTTPS origin")
	}
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		return nil, errors.New("games.token_file must supply a TV token")
	}
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(caFile)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("games.ca_file must supply a PEM certificate")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	return &catalogClient{
		base:  "https://" + u.Host + "/api/gaming/tv/v1",
		token: token,
		client: &http.Client{
			Transport: transport, Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *catalogClient) request(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, errCatalogResponse
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errCatalogOffline
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound && path == "/recent" {
		return nil, ErrRecentUnavailable
	}
	if res.StatusCode == http.StatusServiceUnavailable && method == http.MethodDelete {
		return nil, errCatalogOffline
	}
	if res.StatusCode == http.StatusNotFound && strings.HasSuffix(path, "/cover") && method == http.MethodGet {
		return nil, ErrCoverMissing
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return nil, ErrTVToken
	}
	// Never show response text from a server or proxy.
	var reply struct {
		Error string `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&reply) == nil {
		switch reply.Error {
		case "host_offline":
			return nil, ErrHostOffline
		case "session_busy":
			return nil, ErrSessionBusy
		case "game_missing":
			return nil, ErrGameMissing
		case "unsupported_console":
			return nil, ErrUnsupportedConsole
		case "core_missing":
			return nil, ErrCoreMissing
		}
	}
	return nil, errors.New("The games service could not complete the request")
}

func (c *catalogClient) json(ctx context.Context, method, path string, body io.Reader, dst any) error {
	res, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(data) > limit || json.Unmarshal(data, dst) != nil {
		return errCatalogResponse
	}
	return nil
}

func (c *catalogClient) Systems(ctx context.Context) ([]System, error) {
	var reply struct {
		Systems []System `json:"systems"`
	}
	if err := c.json(ctx, http.MethodGet, "/systems", nil, &reply); err != nil {
		return nil, err
	}
	if reply.Systems == nil {
		return nil, errCatalogResponse
	}
	for _, system := range reply.Systems {
		if !validName(system.ID) || !validName(system.Label) || system.Count < 0 {
			return nil, errCatalogResponse
		}
	}
	return reply.Systems, nil
}

func (c *catalogClient) Games(ctx context.Context, systemID, query, cursor string) (Page, error) {
	params := url.Values{}
	if systemID != "" {
		params.Set("system", systemID)
	}
	if query != "" {
		params.Set("q", query)
	}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	path := "/games"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	return c.gamePage(ctx, path, cursor)
}

func (c *catalogClient) Recent(ctx context.Context) ([]Game, error) {
	page, err := c.gamePage(ctx, "/recent", "")
	if err != nil {
		return nil, err
	}
	if len(page.Games) > 20 || page.NextCursor != "" {
		return nil, errCatalogResponse
	}
	return page.Games, nil
}

func (c *catalogClient) gamePage(ctx context.Context, path, cursor string) (Page, error) {
	var page Page
	if err := c.json(ctx, http.MethodGet, path, nil, &page); err != nil {
		return Page{}, err
	}
	if page.Games == nil || len(page.Games) > 48 || (page.NextCursor != "" && page.NextCursor == cursor) {
		return Page{}, errCatalogResponse
	}
	for i, game := range page.Games {
		if !validID(game.ID) || !validName(game.SystemID) || !validName(game.Title) {
			return Page{}, errCatalogResponse
		}
		if game.FullTitle != "" && (!validName(game.FullTitle) || len(game.FullTitle) > 255) {
			page.Games[i].FullTitle = ""
		}
	}
	return page, nil
}

func validID(id string) bool { return validName(id) && id != "." && id != ".." }

func (c *catalogClient) Cover(ctx context.Context, id string) (io.ReadCloser, error) {
	if !validID(id) {
		return nil, ErrCoverMissing
	}
	res, err := c.request(ctx, http.MethodGet, "/games/"+url.PathEscape(id)+"/cover", nil)
	if err != nil {
		return nil, err
	}
	const limit = 10 << 20
	if res.ContentLength > limit {
		res.Body.Close()
		return nil, errCatalogResponse
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(res.Body, limit), res.Body}, nil
}

func (c *catalogClient) Prepare(ctx context.Context, gameID, requestID string, options LaunchOptions) (Launch, error) {
	body, err := json.Marshal(struct {
		GameID    string `json:"game_id"`
		RequestID string `json:"request_id"`
		LaunchOptions
	}{gameID, requestID, options})
	if err != nil {
		return Launch{}, err
	}
	var launch Launch
	if err := c.json(ctx, http.MethodPost, "/launches", bytes.NewReader(body), &launch); err != nil {
		return Launch{}, err
	}
	if !validID(launch.ID) || !validName(launch.App) {
		return Launch{}, errCatalogResponse
	}
	return launch, nil
}

func (c *catalogClient) Cancel(ctx context.Context, id string) error {
	if !validID(id) {
		return errCatalogResponse
	}
	path := "/launches/" + url.PathEscape(id)
	res, err := c.request(ctx, http.MethodDelete, path, nil)
	if errors.Is(err, errCatalogOffline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
			res, err = c.request(ctx, http.MethodDelete, path, nil)
		}
	}
	if err != nil {
		return err
	}
	return res.Body.Close()
}
