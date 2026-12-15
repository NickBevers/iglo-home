package jellyfin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

// Provider puts the Jellyfin client behind the screens' video.Provider. It
// keeps the calls and the copy the Films and series screens used before.
type Provider struct {
	Client      *Client
	SessionPath string
}

func (p *Provider) Name() string { return "Jellyfin" }

func (p *Provider) Catalog(context.Context) (video.Catalog, error) {
	saved, err := LoadSession(p.SessionPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, video.ErrSignedOut
	}
	if err != nil {
		return nil, err
	}
	client, err := p.Client.Authenticated(saved)
	if err != nil {
		return nil, video.ErrSignedOut
	}
	return catalog{client}, nil
}

func (p *Provider) BeginSignIn(ctx context.Context) (video.SignIn, error) {
	connection, err := p.Client.BeginQuickConnect(ctx)
	if err != nil {
		return video.SignIn{}, err
	}
	return video.SignIn{
		Code: connection.Code, Secret: connection.Secret,
		Title:        "Sign in to Jellyfin",
		CodeLabel:    "QUICK CONNECT CODE",
		Address:      p.Client.base.Scheme + "://" + p.Client.base.Host,
		Instructions: "Open Jellyfin on a signed-in device, go to Quick Connect, and enter the code shown here.",
		Waiting:      "Approve the code in Jellyfin, then try again.",
	}, nil
}

func (p *Provider) FinishSignIn(ctx context.Context, signIn video.SignIn) (bool, error) {
	secret, _ := signIn.Secret.(string)
	approved, err := p.Client.PollQuickConnect(ctx, secret)
	if err != nil || !approved {
		return false, err
	}
	session, err := p.Client.FinishQuickConnect(ctx, secret)
	if err != nil {
		return false, err
	}
	return true, StoreSession(p.SessionPath, session)
}

type catalog struct{ client *Client }

func (c catalog) Libraries(ctx context.Context) ([]video.Library, error) {
	items, err := c.client.Libraries(ctx)
	var status *StatusError
	if errors.As(err, &status) && status.Code == http.StatusUnauthorized {
		return nil, video.ErrSignedOut
	}
	if err != nil {
		return nil, err
	}
	var libraries []video.Library
	for _, library := range items {
		switch strings.ToLower(library.CollectionType) {
		case "", "movies", "tvshows", "mixed", "boxsets":
			converted := video.Library{ID: library.ID, Name: library.Name}
			switch strings.ToLower(library.CollectionType) {
			case "movies":
				converted.Kind = video.FilmLibrary
			case "tvshows":
				converted.Kind = video.SeriesLibrary
			}
			libraries = append(libraries, converted)
		}
	}
	return libraries, nil
}

// The home lists have no paging in Jellyfin, so the cursor is ignored.
func (c catalog) ContinueWatching(ctx context.Context, _ string, limit int) (video.Page, error) {
	items, err := c.client.ContinueWatching(ctx, limit)
	return page(items), unauthorized(err)
}

// unauthorizedError keeps Jellyfin's message and status but tells the
// dashboard, through video.SignedOut, to ask for sign in, as it did before
// the provider seam. Catalogue pages keep showing the error.
type unauthorizedError struct{ err error }

func (e unauthorizedError) Error() string   { return e.err.Error() }
func (e unauthorizedError) Unwrap() error   { return e.err }
func (e unauthorizedError) SignedOut() bool { return true }

func unauthorized(err error) error {
	var status *StatusError
	if errors.As(err, &status) && status.Code == http.StatusUnauthorized {
		return unauthorizedError{err}
	}
	return err
}

func (c catalog) NextUp(ctx context.Context, _ string, limit int) (video.Page, error) {
	items, err := c.client.NextUp(ctx, limit)
	return page(items), err
}

func (c catalog) RecentlyAdded(ctx context.Context, library, _ string, limit int) (video.Page, error) {
	items, err := c.client.Latest(ctx, library, limit)
	return page(items), err
}

func (c catalog) Browse(ctx context.Context, library, cursor string, limit int) (video.Page, error) {
	return c.browse(ctx, Browse{ParentID: library, Limit: limit}, cursor)
}

func (c catalog) Search(ctx context.Context, query, cursor string, limit int) (video.Page, error) {
	return c.browse(ctx, Browse{Query: query, Limit: limit}, cursor)
}

// browse turns Jellyfin's start index into the screens' cursor.
func (c catalog) browse(ctx context.Context, request Browse, cursor string) (video.Page, error) {
	request.Start = startIndex(cursor)
	result, err := c.client.Browse(ctx, request)
	if err != nil {
		return video.Page{}, err
	}
	return pageAt(result, request.Start), nil
}

func (c catalog) Seasons(ctx context.Context, series string) (video.Page, error) {
	items, err := c.client.Seasons(ctx, series)
	return page(items), err
}

func (c catalog) Episodes(ctx context.Context, series, season, cursor string, limit int) (video.Page, error) {
	start := startIndex(cursor)
	result, err := c.client.Episodes(ctx, series, season, start, limit)
	if err != nil {
		return video.Page{}, err
	}
	return pageAt(result, start), nil
}

func (c catalog) Item(ctx context.Context, id string) (video.Item, error) {
	item, err := c.client.Item(ctx, id)
	return convert(item), err
}

func (c catalog) Artwork(ctx context.Context, item video.Item, kind video.ArtKind, width, height int) (io.ReadCloser, error) {
	if kind == video.Backdrop {
		return c.client.Backdrop(ctx, item.ID, width, height)
	}
	return c.client.Poster(ctx, item.ID, width, height)
}

func (c catalog) LibraryKeys(ctx context.Context, id string) ([]string, error) {
	parents, err := c.client.Ancestors(ctx, id)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, 2*len(parents))
	for _, parent := range parents {
		keys = append(keys, parent.Name, parent.ID)
	}
	return keys, nil
}

func (c catalog) Prepare(ctx context.Context, id string, languages video.Languages) (video.Playback, error) {
	playback, err := c.client.PreparePlaybackWithLanguages(ctx, id, languages)
	if err != nil {
		return nil, err
	}
	return &session{client: c.client, playback: playback}, nil
}

type session struct {
	client   *Client
	playback Playback
}

func (s *session) Request(offset time.Duration) mpv.Request {
	return mpv.Request{
		Source: s.playback.URL, Headers: s.playback.Headers, HDR: s.playback.HDR,
		HDR10Scanout: s.playback.HDR10Scanout, FrameRate: s.playback.FrameRate, Start: offset,
		Tracks: s.playback.Tracks, SubtitlesDisabled: s.playback.SubtitlesDisabled,
	}
}

// Report sends what the screens reported to Jellyfin before. Jellyfin reads
// pause from the next progress report, so pause and seek send nothing.
func (s *session) Report(ctx context.Context, report video.Report) error {
	state := PlaybackState{Position: report.Position, Paused: report.Paused, Failed: report.Outcome == video.Failed}
	switch report.Kind {
	case video.Start:
		return s.client.Started(ctx, s.playback, state)
	case video.Progress:
		return s.client.Progress(ctx, s.playback, state)
	case video.Stop:
		return s.client.Stopped(ctx, s.playback, state)
	}
	return nil
}

func (s *session) Logical(position time.Duration) time.Duration { return position }

func (s *session) Check(context.Context) error { return nil }

func startIndex(cursor string) int {
	start, err := strconv.Atoi(cursor)
	if err != nil || start < 0 {
		return 0
	}
	return start
}

func pageAt(result Page, start int) video.Page {
	converted := page(result.Items)
	converted.Offset, converted.Total = start, result.TotalRecordCount
	if start+len(result.Items) < result.TotalRecordCount && len(result.Items) > 0 {
		converted.Next = strconv.Itoa(start + len(result.Items))
	}
	return converted
}

func page(items []Item) video.Page {
	result := video.Page{Items: make([]video.Item, 0, len(items))}
	for _, item := range items {
		result.Items = append(result.Items, convert(item))
	}
	return result
}

func convert(item Item) video.Item {
	converted := video.Item{
		ID: item.ID, Title: item.Name, SeriesID: item.SeriesID, SeasonID: item.SeasonID, SeriesTitle: item.SeriesName, Overview: item.Overview,
		Year:     item.ProductionYear,
		Resume:   time.Duration(min(item.UserData.PlaybackPositionTicks, (1<<63-1)/100)) * 100,
		Duration: time.Duration(min(item.RunTimeTicks, (1<<63-1)/100)) * 100,
		Watched:  item.UserData.Played,
		AddedAt:  item.DateCreated,
	}
	if item.ParentIndexNumber != nil {
		converted.Season = *item.ParentIndexNumber
	}
	if item.IndexNumber != nil {
		if item.Type == "Season" {
			converted.Season = *item.IndexNumber
		} else {
			converted.Episode = *item.IndexNumber
		}
	}
	converted.Numbered = item.Type == "Episode" && item.IndexNumber != nil && item.ParentIndexNumber != nil
	if len(item.BackdropImageTags) > 0 {
		converted.Backdrop, converted.HasBackdrop = item.BackdropImageTags[0], true
	}
	switch item.Type {
	case "Movie":
		converted.Kind = video.Film
	case "Series":
		converted.Kind = video.Series
	case "Season":
		converted.Kind = video.Season
	case "Episode":
		converted.Kind = video.Episode
	}
	converted.Art, converted.HasArt = item.ImageTags["Primary"]
	return converted
}
