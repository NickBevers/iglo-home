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
	"slices"
	"strings"
	"time"
)

var (
	ErrTVToken = errors.New("Check the TV token for games")
	// ErrNoToken is a TV without a token it can use.
	ErrNoToken            = errors.New("games.token_file must supply a TV token")
	ErrCoverMissing       = errors.New("No game cover is available")
	ErrRecentUnavailable  = errors.New("Recently played is unavailable")
	ErrSessionBusy        = errors.New("A game session is already in use")
	ErrGameMissing        = errors.New("This game is no longer available")
	ErrUnsupportedConsole = errors.New("This console cannot launch games yet")
	ErrCoreMissing        = errors.New("The emulator for this console is missing")
	ErrCheckpointMissing  = errors.New("This checkpoint is no longer available")
	ErrCheckpointOld      = errors.New("This checkpoint needs a different emulator version")
	ErrCatalogOffline     = errors.New("Cannot reach the games service")
	errCatalogResponse    = errors.New("Invalid reply from the games service")

	// ErrNoRoute is an older catalog, which answers a plain 404.
	ErrNoRoute = errors.New("The games service does not offer this yet")
	// ErrRemoveUnsupported is a service that cannot remove recent games.
	ErrRemoveUnsupported = errors.New("The game service needs an update")
)

// catalogErrors holds our own text for each error code.
var catalogErrors = map[string]error{
	"host_offline":             ErrHostOffline,
	"session_busy":             ErrSessionBusy,
	"game_missing":             ErrGameMissing,
	"system_missing":           errors.New("This console is no longer available"),
	"invalid_cursor":           ErrCursor,
	"unsupported_console":      ErrUnsupportedConsole,
	"core_missing":             ErrCoreMissing,
	"checkpoints_unavailable":  errors.New("Checkpoints are not available"),
	"checkpoint_missing":       ErrCheckpointMissing,
	"core_mismatch":            ErrCheckpointOld,
	"checkpoint_limit":         errors.New("There are too many checkpoints for this game"),
	"event_applied":            errors.New("This save already has this gift"),
	"event_missing":            errors.New("This event is no longer available"),
	"events_unavailable":       errors.New("Events are not available right now"),
	"save_changed":             errors.New("The save changed. Open the preview again."),
	"save_missing":             errors.New("Save in the game first, then try again"),
	"save_unsupported":         errors.New("This save does not work with events"),
	"pc_full":                  errors.New("The PC boxes are full. Make room in the game, save and quit."),
	"key_items_full":           errors.New("Key Items is full. Make room in the game, save and quit."),
	"gift_waiting":             errors.New("A gift is still being delivered. Continue the game, save and quit."),
	"gift_slots_full":          errors.New("Too many gifts are waiting. Collect one in the game, save and quit."),
	"save_first":               errors.New("Continue the game, save normally and quit. Then try again."),
	"emerald_save_unsupported": errors.New("The game's save could not be used. Continue the game, save normally and quit."),
	"backup_missing":           errors.New("This backup is no longer available"),
	"invalid_request":          errors.New("The games service refused the request"),
}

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
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(caFile)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("games.ca_file must supply a PEM certificate")
	}
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		return nil, ErrNoToken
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
		if stopped := stoppedBy(ctx); stopped != nil {
			return nil, stopped
		}
		return nil, ErrCatalogOffline
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound && path == "/recent" {
		return nil, ErrRecentUnavailable
	}
	if res.StatusCode == http.StatusServiceUnavailable && method == http.MethodDelete {
		return nil, ErrCatalogOffline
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
		if known := catalogErrors[reply.Error]; known != nil {
			return nil, known
		}
	}
	// An older service can also refuse the verb on a path it knows.
	if res.StatusCode == http.StatusNotFound ||
		res.StatusCode == http.StatusMethodNotAllowed && method == http.MethodDelete && strings.HasPrefix(path, "/recent/") {
		return nil, ErrNoRoute
	}
	return nil, errors.New("The games service could not complete the request")
}

func (c *catalogClient) json(ctx context.Context, method, path string, body io.Reader, dst any) error {
	res, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	return decode(ctx, res, dst)
}

// stoppedBy tells a service that is too slow from a request that nobody waits
// for any more.
func stoppedBy(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrCatalogOffline
	}
	return ctx.Err()
}

// only refuses a success that is not the one the route promises.
func only(res *http.Response, status int) error {
	if res.StatusCode != status {
		res.Body.Close()
		return errCatalogResponse
	}
	return nil
}

func decode(ctx context.Context, res *http.Response, dst any) error {
	defer res.Body.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if stopped := stoppedBy(ctx); stopped != nil {
		return stopped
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

// RemoveRecent takes one save of a game off the list. Removing an entry that
// is not there also succeeds.
func (c *catalogClient) RemoveRecent(ctx context.Context, gameID string, save Save) error {
	if !validID(gameID) || save != MainSave && save != EventSave {
		return errCatalogResponse
	}
	path := "/recent/" + url.PathEscape(gameID)
	if save == EventSave {
		path += "?save=event"
	}
	res, err := c.request(ctx, http.MethodDelete, path, nil)
	// A service without the history or the verb answers 404.
	if errors.Is(err, ErrNoRoute) {
		return ErrRemoveUnsupported
	}
	if err != nil {
		return err
	}
	if err := only(res, http.StatusNoContent); err != nil {
		return err
	}
	return res.Body.Close()
}

func (c *catalogClient) gamePage(ctx context.Context, path, cursor string) (Page, error) {
	var page Page
	if err := c.json(ctx, http.MethodGet, path, nil, &page); err != nil {
		return Page{}, err
	}
	if page.Games == nil || len(page.Games) > 48 || (page.NextCursor != "" && page.NextCursor == cursor) {
		return Page{}, errCatalogResponse
	}
	// An entry for a save this TV does not know would start the wrong one.
	page.Games = slices.DeleteFunc(page.Games, func(game Game) bool { return game.Save != MainSave && game.Save != EventSave })
	for i, game := range page.Games {
		if !validID(game.ID) || !validName(game.SystemID) || !validName(game.Title) {
			return Page{}, errCatalogResponse
		}
		if game.FullTitle != "" && !validFullTitle(game.FullTitle) {
			page.Games[i].FullTitle = ""
		}
	}
	return page, nil
}

func validFullTitle(title string) bool { return validName(title) && len(title) <= 255 }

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
	// The catalog refuses unknown fields, so send only what is asked for.
	fields := map[string]any{"game_id": gameID, "request_id": requestID}
	if options.AutoSave {
		fields["auto_save"] = true
	}
	if options.CheckpointID != "" {
		if !options.AutoSave || !routeID.MatchString(options.CheckpointID) {
			return Launch{}, errCatalogResponse
		}
		fields["checkpoint_id"] = options.CheckpointID
	}
	switch options.Save {
	case MainSave:
	case EventSave:
		fields["save"] = options.Save
	default:
		return Launch{}, errCatalogResponse
	}
	body, err := json.Marshal(fields)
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
	if errors.Is(err, ErrCatalogOffline) {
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
