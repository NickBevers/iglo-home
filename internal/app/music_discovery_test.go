package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-music/api"
)

func TestMusicDiscoveryOpensCatalogDetailsAndPlaysSongs(t *testing.T) {
	artist := api.Artist{ID: "artist", Name: "Example Artist", Albums: 1, Tracks: 1}
	genre := api.Genre{ID: "genre", Name: "Jazz", Albums: 1, Tracks: 1}
	album := api.Album{ID: "album", Name: "Example Album", ArtistID: artist.ID, Cover: "song", Genres: []string{genre.Name}}
	track := api.Track{ID: "song", Title: "Example Song", Artist: artist.Name, AlbumID: album.ID}
	mux := http.NewServeMux()
	for path, body := range map[string]any{
		"/library/api/artists":               []api.Artist{artist},
		"/library/api/albums":                []api.Album{album},
		"/library/api/artists/artist":        api.ArtistView{Artist: artist, AlbumList: []api.Album{album}},
		"/library/api/artists/artist/tracks": []api.Track{track},
		"/library/api/genres":                []api.Genre{genre},
		"/library/api/genres/genre":          api.GenreView{Genre: genre, AlbumList: []api.Album{album}},
		"/library/api/genres/genre/tracks":   []api.Track{track},
	} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(body) })
	}
	played := make(chan api.PlayRequest, 2)
	mux.HandleFunc("POST /api/play", func(w http.ResponseWriter, r *http.Request) {
		var req api.PlayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		played <- req
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client, err := music.New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	m := musicScreen{client}
	ctx := t.Context()
	for _, group := range []struct {
		name, kind string
		load       catalogLoader
	}{
		{artist.Name, "Artist", m.artists},
		{genre.Name, "Genre", m.genres},
	} {
		page, err := group.load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if page.musicBrowse.Shelves[0].Directory != group.kind || page.entries[0].artID != album.ID {
			t.Fatalf("directory did not use album art: %+v", page)
		}
		detail, err := page.entries[0].open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		view := detail.musicBrowse
		if view.Discovery.Title != group.name || view.Discovery.ArtKey != album.ID || len(view.Shelves) != 2 || view.Shelves[0].Title != "Albums" || view.Shelves[1].Title != "Tracks" {
			t.Fatalf("unexpected discovery detail: %+v", view)
		}
		song := detail.entries[view.Shelves[1].Start]
		if song.row.Title != track.Title || song.after == nil {
			t.Fatalf("track is missing or does not enter playback: %+v", song.row)
		}
		if err := song.run(ctx, nil); err != nil {
			t.Fatal(err)
		}
		if req := <-played; len(req.Tracks) != 1 || req.Tracks[0] != track.ID {
			t.Fatalf("unexpected play request: %+v", req)
		}
	}
}
