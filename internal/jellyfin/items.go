package jellyfin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Item holds the shared fields returned by the Jellyfin v12.4 library routes.
type Item struct {
	ID             string
	Name           string
	Type           string
	CollectionType string
	// SeriesId and SeasonId are on Jellyfin 12.4 BaseItemDto, checked on 2026-12-13.
	SeriesID          string
	SeasonID          string
	SeriesName        string
	ProductionYear    int
	DateCreated       time.Time
	IndexNumber       *int
	ParentIndexNumber *int
	Overview          string
	ImageTags         map[string]string
	BackdropImageTags []string
	RunTimeTicks      int64
	UserData          struct {
		PlaybackPositionTicks int64
		Played                bool
	}
}

type Page struct {
	Items            []Item
	TotalRecordCount int
}

type Browse struct {
	ParentID string
	Query    string
	Start    int
	Limit    int
}

func (c *Client) Libraries(ctx context.Context) ([]Item, error) {
	page, err := c.items(ctx, "/UserViews", nil)
	return page.Items, err
}

func (c *Client) ContinueWatching(ctx context.Context, limit int) ([]Item, error) {
	page, err := c.items(ctx, "/UserItems/Resume", url.Values{
		"limit": {limitValue(limit)}, "mediaTypes": {"Video"}, "enableUserData": {"true"},
	})
	return page.Items, err
}

func (c *Client) NextUp(ctx context.Context, limit int) ([]Item, error) {
	page, err := c.items(ctx, "/Shows/NextUp", url.Values{
		"limit": {limitValue(limit)}, "enableResumable": {"false"}, "enableUserData": {"true"},
	})
	return page.Items, err
}

// Latest requests the optional DateCreated field for cross-library ordering.
// Checked against the Jellyfin 12.4.0 OpenAPI schema on 2026-12-15.
func (c *Client) Latest(ctx context.Context, libraryID string, limit int) ([]Item, error) {
	if !validSegment(libraryID) {
		return nil, errors.New("invalid Jellyfin library")
	}
	var result []Item
	err := c.get(ctx, "/Items/Latest", url.Values{
		"parentId": {libraryID}, "limit": {limitValue(limit)}, "fields": {"DateCreated"},
		"includeItemTypes": {"Movie,Episode"}, "enableUserData": {"true"}, "groupItems": {"false"},
	}, &result)
	return result, err
}

func (c *Client) Browse(ctx context.Context, request Browse) (Page, error) {
	query := url.Values{
		"startIndex": {strconv.Itoa(max(0, request.Start))},
		"limit":      {limitValue(request.Limit)}, "sortBy": {"SortName"}, "enableUserData": {"true"},
	}
	if request.ParentID != "" {
		if !validSegment(request.ParentID) {
			return Page{}, errors.New("invalid Jellyfin library")
		}
		query.Set("parentId", request.ParentID)
	}
	if search := strings.TrimSpace(request.Query); search != "" {
		query.Set("searchTerm", search)
		query.Set("recursive", "true")
		query.Set("includeItemTypes", "Movie,Series,Episode")
	} else if request.ParentID != "" {
		query.Set("recursive", "true")
		query.Set("includeItemTypes", "Movie,Series")
	}
	return c.items(ctx, "/Items", query)
}

func (c *Client) Seasons(ctx context.Context, id string) ([]Item, error) {
	if !validSegment(id) {
		return nil, errors.New("invalid Jellyfin series")
	}
	page, err := c.items(ctx, "/Shows/"+id+"/Seasons", url.Values{"enableUserData": {"true"}})
	return page.Items, err
}

func (c *Client) Episodes(ctx context.Context, seriesID, seasonID string, start, limit int) (Page, error) {
	if !validSegment(seriesID) || !validSegment(seasonID) {
		return Page{}, errors.New("invalid Jellyfin season")
	}
	return c.items(ctx, "/Shows/"+seriesID+"/Episodes", url.Values{
		"seasonId": {seasonID}, "startIndex": {strconv.Itoa(max(0, start))},
		"limit": {limitValue(limit)}, "enableUserData": {"true"},
	})
}

func (c *Client) Item(ctx context.Context, id string) (Item, error) {
	var item Item
	if !validSegment(id) {
		return item, errors.New("invalid Jellyfin item")
	}
	err := c.get(ctx, "/Items/"+id, nil, &item)
	return item, err
}

// Poster returns the image body. The caller closes it.
func (c *Client) Poster(ctx context.Context, id string, width, height int) (io.ReadCloser, error) {
	return c.itemImage(ctx, id, "Primary", width, height)
}

// Backdrop returns the first backdrop using the route checked on Jellyfin
// 12.4.0 on 2026-12-11. The caller closes the body.
func (c *Client) Backdrop(ctx context.Context, id string, width, height int) (io.ReadCloser, error) {
	return c.itemImage(ctx, id, "Backdrop/0", width, height)
}

func (c *Client) itemImage(ctx context.Context, id, kind string, width, height int) (io.ReadCloser, error) {
	if c.token == "" || !validSegment(id) {
		return nil, errors.New("invalid Jellyfin image request")
	}
	response, err := c.request(ctx, http.MethodGet, "/Items/"+id+"/Images/"+kind, url.Values{
		"maxWidth":  {strconv.Itoa(min(max(1, width), 1920))},
		"maxHeight": {strconv.Itoa(min(max(1, height), 1080))},
	}, nil)
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

func (c *Client) items(ctx context.Context, path string, query url.Values) (Page, error) {
	var page Page
	err := c.get(ctx, path, query, &page)
	return page, err
}

func (c *Client) get(ctx context.Context, path string, query url.Values, result any) error {
	if c.token == "" {
		return errors.New("sign in to Jellyfin first")
	}
	if query == nil {
		query = make(url.Values)
	}
	query.Set("userId", c.userID)
	return c.json(ctx, http.MethodGet, path, query, nil, result)
}

func limitValue(limit int) string {
	if limit <= 0 {
		return "40"
	}
	return strconv.Itoa(min(limit, 200))
}

// Ancestors uses the LibraryController route checked against Jellyfin v12.4
// on 2026-12-10.
func (c *Client) Ancestors(ctx context.Context, id string) ([]Item, error) {
	if !validSegment(id) {
		return nil, errors.New("invalid Jellyfin item")
	}
	var result []Item
	err := c.get(ctx, "/Items/"+id+"/Ancestors", nil, &result)
	return result, err
}
