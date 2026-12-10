package music

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/NickBevers/iglo-music/api"
)

const (
	library       = "/library/api/"
	maxCoverBytes = 4 << 20
)

// The library paths are checked against iglo-music revision 3ba1343c768b
// on 2026-12-10. See docs/api.md and internal/server in that repository.
func (c *Client) Artists(ctx context.Context) ([]api.Artist, error) {
	return getJSON[[]api.Artist](ctx, c, library+"artists", nil)
}

func (c *Client) Artist(ctx context.Context, id string) (api.ArtistView, error) {
	return libraryItem[api.ArtistView](ctx, c, "artists", id, "")
}

func (c *Client) ArtistTracks(ctx context.Context, id string) ([]api.Track, error) {
	return libraryItem[[]api.Track](ctx, c, "artists", id, "/tracks")
}

func (c *Client) Albums(ctx context.Context) ([]api.Album, error) {
	return getJSON[[]api.Album](ctx, c, library+"albums", nil)
}

func (c *Client) Album(ctx context.Context, id string) (api.AlbumView, error) {
	return libraryItem[api.AlbumView](ctx, c, "albums", id, "")
}

func (c *Client) Genres(ctx context.Context) ([]api.Genre, error) {
	return getJSON[[]api.Genre](ctx, c, library+"genres", nil)
}

func (c *Client) Genre(ctx context.Context, id string) (api.GenreView, error) {
	return libraryItem[api.GenreView](ctx, c, "genres", id, "")
}

func (c *Client) GenreTracks(ctx context.Context, id string) ([]api.Track, error) {
	return libraryItem[[]api.Track](ctx, c, "genres", id, "/tracks")
}

func (c *Client) Playlists(ctx context.Context) ([]api.Playlist, error) {
	return getJSON[[]api.Playlist](ctx, c, library+"playlists", nil)
}

func (c *Client) Playlist(ctx context.Context, name string) (api.Playlist, error) {
	return libraryItem[api.Playlist](ctx, c, "playlists", name, "")
}

func (c *Client) Tracks(ctx context.Context) ([]api.Track, error) {
	return getJSON[[]api.Track](ctx, c, library+"tracks", nil)
}

func (c *Client) Track(ctx context.Context, id string) (api.Track, error) {
	return libraryItem[api.Track](ctx, c, "tracks", id, "")
}

func (c *Client) Search(ctx context.Context, query string) (api.SearchResult, error) {
	return getJSON[api.SearchResult](ctx, c, library+"search", url.Values{"q": {query}})
}

// Cover opens the album JPEG. The caller must close it.
func (c *Client) Cover(ctx context.Context, albumID string) (io.ReadCloser, error) {
	path, err := itemPath("albums", albumID, "/cover")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	res, err := c.request(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	return &coverReader{Reader: io.LimitReader(res.Body, maxCoverBytes), body: res.Body, cancel: cancel}, nil
}

type coverReader struct {
	io.Reader
	body   io.Closer
	cancel context.CancelFunc
}

func (r *coverReader) Close() error {
	defer r.cancel()
	return r.body.Close()
}

func libraryItem[T any](ctx context.Context, c *Client, kind, id, suffix string) (T, error) {
	path, err := itemPath(kind, id, suffix)
	if err != nil {
		var zero T
		return zero, err
	}
	return getJSON[T](ctx, c, path, nil)
}

func itemPath(kind, id, suffix string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", errors.New("invalid music library ID or playlist name")
	}
	return library + kind + "/" + url.PathEscape(id) + suffix, nil
}
