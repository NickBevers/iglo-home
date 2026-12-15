package music

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-music/api"
)

const token = "test-player-token"

func TestLibraryAndState(t *testing.T) {
	track := api.Track{ID: "one", Title: "One", AlbumID: "album"}
	artist := api.Artist{ID: "artist", Name: "Artist"}
	album := api.Album{ID: "album", Name: "Album"}
	genre := api.Genre{ID: "genre", Name: "Genre"}
	playlist := api.Playlist{Name: "Mix / night + day", Tracks: []api.Track{track}}
	list := []api.Track{track}

	cases := []struct {
		path string
		want any
		call func(context.Context, *Client) (any, error)
	}{
		{"/api/state", api.PlayerState{State: api.Playing, Track: &track, Index: 0}, asAny((*Client).State)},
		{"/library/api/artists", []api.Artist{artist}, asAny((*Client).Artists)},
		{"/library/api/artists/artist", api.ArtistView{Artist: artist, AlbumList: []api.Album{album}}, asAnyWith((*Client).Artist, "artist")},
		{"/library/api/artists/artist/tracks", list, asAnyWith((*Client).ArtistTracks, "artist")},
		{"/library/api/albums", []api.Album{album}, asAny((*Client).Albums)},
		{"/library/api/albums/album", api.AlbumView{Album: album, TrackList: list}, asAnyWith((*Client).Album, "album")},
		{"/library/api/genres", []api.Genre{genre}, asAny((*Client).Genres)},
		{"/library/api/genres/genre", api.GenreView{Genre: genre, AlbumList: []api.Album{album}}, asAnyWith((*Client).Genre, "genre")},
		{"/library/api/genres/genre/tracks", list, asAnyWith((*Client).GenreTracks, "genre")},
		{"/library/api/playlists", []api.Playlist{{Name: playlist.Name}}, asAny((*Client).Playlists)},
		{"/library/api/playlists/Mix%20%2F%20night%20+%20day", playlist, asAnyWith((*Client).Playlist, playlist.Name)},
		{"/library/api/tracks", list, asAny((*Client).Tracks)},
		{"/library/api/tracks/one", track, asAnyWith((*Client).Track, "one")},
		{"/library/api/search?q=one+%26+two", api.SearchResult{Tracks: list}, asAnyWith((*Client).Search, "one & two")},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if path := r.URL.EscapedPath(); path != "/music"+strings.Split(tc.path, "?")[0] {
					t.Errorf("path %q, want %q", path, tc.path)
				}
				if got := strings.TrimPrefix(r.URL.RequestURI(), "/music"); got != tc.path {
					t.Errorf("request URI %q, want %q", got, tc.path)
				}
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("X-Iglo-Request") != "" {
					t.Error("unexpected library request headers or method")
				}
				if err := json.NewEncoder(w).Encode(tc.want); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			c := mustClient(t, server.URL+"/music/")
			got, err := tc.call(context.Background(), c)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestPlaybackCommands(t *testing.T) {
	cases := []struct {
		path string
		body string
		call func(*Client, context.Context) error
	}{
		{"play", `{"tracks":["one"],"index":0,"shuffle":true}`, use((*Client).Play, api.PlayRequest{Tracks: []string{"one"}, Shuffle: true})},
		{"queue/add", `{"tracks":["two"],"next":true}`, use((*Client).Add, api.AddRequest{Tracks: []string{"two"}, Next: true})},
		{"jump", `{"index":1}`, use((*Client).Jump, 1)},
		{"queue/remove", `{"index":1}`, use((*Client).Remove, 1)},
		{"queue/move", `{"from":2,"to":0}`, func(c *Client, ctx context.Context) error { return c.Move(ctx, 2, 0) }},
		{"queue/clear", "", (*Client).Clear},
		{"shuffle", `{"on":true}`, use((*Client).Shuffle, true)},
		{"repeat", `{"mode":"all"}`, use((*Client).Repeat, api.RepeatAll)},
		{"volume", `{"volume":30}`, use((*Client).Volume, 30)},
		{"seek", `{"position":12.5}`, use((*Client).Seek, 12.5)},
		{"toggle", "", (*Client).Toggle},
		{"pause", "", (*Client).Pause},
		{"resume", "", (*Client).Resume},
		{"stop", "", (*Client).Stop},
		{"next", "", (*Client).Next},
		{"previous", "", (*Client).Previous},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/"+tc.path || r.Method != http.MethodPost {
					t.Errorf("request %s %s, want POST /api/%s", r.Method, r.URL.Path, tc.path)
				}
				if r.Header.Get("X-Iglo-Request") != "1" || r.Header.Get("Authorization") != "Bearer "+token {
					t.Error("missing the request marker or player authorization")
				}
				if tc.body != "" && r.Header.Get("Content-Type") != "application/json" {
					t.Error("missing JSON content type")
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != tc.body {
					t.Errorf("request body %q, %v, want %q", body, err, tc.body)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			if err := tc.call(mustClient(t, server.URL), context.Background()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCoverRedirectAndErrors(t *testing.T) {
	var targetHit atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHit.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/library/api/albums/one/cover":
			if got := r.Header.Get("Authorization"); got != "Bearer "+token {
				t.Error("cover request was not authenticated")
			}
			w.Header().Set("Content-Type", "image/jpeg")
			fmt.Fprint(w, "cover data")
		case "/library/api/albums/two/cover":
			http.Redirect(w, r, target.URL, http.StatusFound)
		default:
			http.Error(w, token, http.StatusUnauthorized)
		}
	}))
	defer server.Close()

	c := mustClient(t, server.URL)
	ctx := context.Background()
	body, err := c.Cover(ctx, "one")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	body.Close()
	if err != nil || string(data) != "cover data" {
		t.Fatalf("cover: %q, %v", data, err)
	}
	if _, err := c.Cover(ctx, "two"); !errors.Is(err, StatusError(http.StatusFound)) || targetHit.Load() {
		t.Fatalf("followed a redirect or returned unexpected error %v", err)
	}
	if _, err := c.State(ctx); err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("unexpected or unsafe error %v", err)
	}
}

func TestEvents(t *testing.T) {
	cases := []struct {
		name      string
		cancel    bool
		wantError error
	}{
		{"eof", false, io.EOF},
		{"cancel", true, context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/events" || r.Header.Get("Authorization") != "Bearer "+token {
					t.Error("unexpected event stream request")
				}
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				fmt.Fprint(w, ": keepalive\n\nevent: background\ndata:\n\nevent: state\ndata:\n\nevent: state")
				w.(http.Flusher).Flush()
				if tc.cancel {
					<-r.Context().Done()
				}
			}))
			defer server.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			count := 0
			err := mustClient(t, server.URL).Events(ctx, func() {
				count++
				if tc.cancel {
					cancel()
				}
			})
			if count != 1 || !errors.Is(err, tc.wantError) {
				t.Fatalf("saw %d notifications and error %v, want one and %v", count, err, tc.wantError)
			}
		})
	}
}

func mustClient(t *testing.T, address string) *Client {
	t.Helper()
	c, err := New(address, token)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func asAny[T any](method func(*Client, context.Context) (T, error)) func(context.Context, *Client) (any, error) {
	return func(ctx context.Context, c *Client) (any, error) { return method(c, ctx) }
}

func asAnyWith[T any](method func(*Client, context.Context, string) (T, error), arg string) func(context.Context, *Client) (any, error) {
	return func(ctx context.Context, c *Client) (any, error) { return method(c, ctx, arg) }
}

func use[T any](method func(*Client, context.Context, T) error, arg T) func(*Client, context.Context) error {
	return func(c *Client, ctx context.Context) error { return method(c, ctx, arg) }
}

func TestPlayerCertificateIsLimitedToHTTPSConnection(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("player credential is missing")
		}
		fmt.Fprint(w, "[]")
	}))
	defer server.Close()

	ca := filepath.Join(t.TempDir(), "player.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: server.Certificate().Raw,
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	withCA, err := NewWithCA(server.URL, token, ca)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := withCA.Playlists(t.Context()); err != nil {
		t.Fatal(err)
	}
	withoutCA, err := New(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := withoutCA.Playlists(t.Context()); err == nil {
		t.Fatal("test certificate was trusted without being configured")
	}
	if _, err := NewWithCA("http://127.0.0.1:8791", token, ca); err == nil {
		t.Fatal("accepted a certificate for a plain HTTP connection")
	}
}
