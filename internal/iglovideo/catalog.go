package iglovideo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/NickBevers/iglo-home/internal/video"
)

// ArtworkWidths are the only widths the artwork route accepts.
var ArtworkWidths = [...]int{160, 320, 640, 1280}

type Library struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	ItemCount int    `json:"item_count"`
}

type Artwork struct {
	Kind     string `json:"kind"`
	Revision string `json:"revision"`
}

type Numbering struct {
	SeriesID       string `json:"series_id"`
	SeriesTitle    string `json:"series_title"`
	SeasonID       string `json:"season_id"`
	SeasonNumber   *int   `json:"season_number"`
	EpisodeNumber  *int   `json:"episode_number"`
	AbsoluteNumber *int   `json:"absolute_number"`
	Special        bool   `json:"special"`
}

type Viewer struct {
	Watched      bool       `json:"watched"`
	ResumeMS     int64      `json:"resume_ms"`
	LastPlayedAt *time.Time `json:"last_played_at"`
}

type Item struct {
	ID          string            `json:"id"`
	LibraryID   string            `json:"library_id"`
	Kind        string            `json:"kind"`
	Title       string            `json:"title"`
	Year        *int              `json:"year"`
	Synopsis    *string           `json:"synopsis"`
	DurationMS  *int64            `json:"duration_ms"`
	AddedAt     time.Time         `json:"added_at"`
	Revision    string            `json:"revision"`
	Artwork     []Artwork         `json:"artwork"`
	Numbering   *Numbering        `json:"numbering"`
	Viewer      *Viewer           `json:"viewer"`
	ProviderIDs map[string]string `json:"provider_ids"`
}

// Collection is the common paged response.
type Collection[T any] struct {
	State      string  `json:"state"`
	Items      []T     `json:"items"`
	Revision   string  `json:"revision"`
	Snapshot   *string `json:"snapshot"`
	NextCursor *string `json:"next_cursor"`
}

func (c *Client) Libraries(ctx context.Context) ([]Library, error) {
	var result Collection[Library]
	if err := c.get(ctx, "/libraries", url.Values{}, &result); err != nil {
		return nil, err
	}
	libraries := make([]video.Library, 0, len(result.Items))
	for _, library := range result.Items {
		converted := video.Library{ID: library.ID, Name: library.Label}
		switch library.Kind {
		case "films":
			converted.Kind = video.FilmLibrary
		case "series":
			converted.Kind = video.SeriesLibrary
		}
		libraries = append(libraries, converted)
	}
	c.mu.Lock()
	// The libraries revision covers the scoped representation. When it
	// changes, the scope may have changed, so the cache starts again.
	if c.scope != "" && c.scope != result.Revision {
		c.clearCache()
	}
	c.scope, c.libraries = result.Revision, libraries
	c.mu.Unlock()
	return result.Items, nil
}

// List reads one page of a paged route. An expired cursor starts again at
// page one, as the contract asks.
func (c *Client) List(ctx context.Context, path string, query url.Values, cursor string, limit int) (Collection[Item], error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("limit", strconv.Itoa(min(max(limit, 1), 100)))
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	var result Collection[Item]
	err := c.get(ctx, path, query, &result)
	var failure *Error
	if cursor != "" && errors.As(err, &failure) && failure.Code == "cursor_expired" {
		query.Del("cursor")
		result = Collection[Item]{}
		err = c.get(ctx, path, query, &result)
	}
	return result, err
}

func (c *Client) Item(ctx context.Context, id string) (Item, error) {
	var result struct {
		State string `json:"state"`
		Item  Item   `json:"item"`
	}
	err := c.get(ctx, "/items/"+url.PathEscape(id), url.Values{}, &result)
	return result.Item, err
}

// Artwork reads a JPEG at the smallest accepted width that covers width.
func (c *Client) Artwork(ctx context.Context, id, kind, revision string, width int) (io.ReadCloser, error) {
	if c.currentToken() == "" {
		return nil, &Error{Status: http.StatusUnauthorized, Code: "unauthorized", State: "signed_out"}
	}
	query := url.Values{"width": {strconv.Itoa(ArtworkWidth(width))}}
	if revision != "" {
		query.Set("rev", revision)
	}
	response, err := c.do(ctx, http.MethodGet, "/items/"+url.PathEscape(id)+"/artwork/"+url.PathEscape(kind), query, nil, nil)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, errors.New("Iglo Video returned no artwork")
	}
	return response.Body, nil
}

// matchItem retains the identity fields from the Iglo Video v1 item response,
// checked against docs/video/api-v1.md on 2026-12-11.
func matchItem(item Item) video.Item {
	converted := convert(item)
	converted.ProviderIDs = item.ProviderIDs
	converted.Revision = item.Revision
	return converted
}

// ArtworkWidth picks one of ArtworkWidths.
func ArtworkWidth(width int) int {
	for _, allowed := range ArtworkWidths {
		if width <= allowed {
			return allowed
		}
	}
	return ArtworkWidths[len(ArtworkWidths)-1]
}

func convert(item Item) video.Item {
	converted := video.Item{ID: item.ID, Kind: video.Kind(item.Kind), Title: item.Title, AddedAt: item.AddedAt}
	if item.Year != nil {
		converted.Year = *item.Year
	}
	if item.Synopsis != nil {
		converted.Overview = *item.Synopsis
	}
	if item.DurationMS != nil {
		converted.Duration = time.Duration(*item.DurationMS) * time.Millisecond
	}
	if item.Viewer != nil {
		converted.Watched = item.Viewer.Watched
		converted.Resume = time.Duration(item.Viewer.ResumeMS) * time.Millisecond
	}
	// Iglo Video v1 lists include these identities in the numbering block.
	// Checked against the season and episode fixtures on 2026-12-13.
	if n := item.Numbering; n != nil {
		converted.SeriesID, converted.SeasonID = n.SeriesID, n.SeasonID
		converted.SeriesTitle = n.SeriesTitle
		converted.Numbered = n.SeasonNumber != nil && n.EpisodeNumber != nil
		if n.SeasonNumber != nil {
			converted.Season = *n.SeasonNumber
		}
		switch {
		case n.EpisodeNumber != nil:
			converted.Episode = *n.EpisodeNumber
		case n.AbsoluteNumber != nil:
			converted.Episode = *n.AbsoluteNumber
		}
	}
	for _, art := range item.Artwork {
		switch {
		case art.Kind == "primary" && !converted.HasArt:
			converted.Art, converted.HasArt = art.Revision, true
		case art.Kind == "backdrop" && !converted.HasBackdrop:
			converted.Backdrop, converted.HasBackdrop = art.Revision, true
		}
	}
	return converted
}

func page(result Collection[Item]) video.Page {
	converted := video.Page{Items: make([]video.Item, 0, len(result.Items)), Scanning: result.State == "scanning"}
	for _, item := range result.Items {
		converted.Items = append(converted.Items, convert(item))
	}
	if result.NextCursor != nil {
		converted.Next = *result.NextCursor
	}
	return converted
}
