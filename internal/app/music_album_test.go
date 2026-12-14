package app

import (
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-music/api"
)

func TestMusicHomeSurfacesArtworkAndAlbumShowsItsCover(t *testing.T) {
	album := api.Album{ID: "covered", Name: "Covered album", Artist: "Artist", Cover: "song"}
	track := api.Track{ID: "song", AlbumID: album.ID, Artist: album.Artist, Title: "Title", Duration: 120}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /library/api/albums", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.Album{{ID: "plain", Name: "Plain album"}, album})
	})
	mux.HandleFunc("GET /library/api/tracks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.Track{{ID: "plain", Title: "Plain song"}, track})
	})
	mux.HandleFunc("GET /library/api/playlists", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.Playlist{})
	})
	mux.HandleFunc("GET /library/api/albums/covered", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(api.AlbumView{Album: album, TrackList: []api.Track{track}})
	})
	mux.HandleFunc("GET /library/api/albums/covered/cover", func(w http.ResponseWriter, _ *http.Request) {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for y := range 8 {
			for x := range 8 {
				img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			}
		}
		_ = jpeg.Encode(w, img, nil)
	})
	played := make(chan api.PlayRequest, 1)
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
	home, err := m.library(t.Context())
	if err != nil || home.entries[home.initialFocus].artID != album.ID {
		t.Fatal("Music Home hid the only song with artwork")
	}
	albumShortcut := home.entries[2]
	if albumShortcut.row.Title != "All albums" || albumShortcut.open == nil {
		t.Fatal("Music Home did not expose a link to the complete album grid")
	}
	allAlbums, err := albumShortcut.open(t.Context())
	if err != nil || len(allAlbums.entries) != 2 || !allAlbums.musicBrowse.Shelves[0].Cards {
		t.Fatal("All albums did not open the complete album grid")
	}
	if got := allAlbums.musicBrowse.Shelves[0].Columns; got != 5 {
		t.Fatalf("All albums has %d columns, want 5", got)
	}
	search := home.entries[home.musicBrowse.SearchIndex()]
	if search.row.Title != "Search" || search.open == nil {
		t.Fatal("Music Home has no header search action")
	}
	albums := home.musicBrowse.Shelves[1]
	if home.entries[albums.Start].artID != album.ID {
		t.Fatal("Music Home hid the only album with artwork")
	}

	detail, err := m.albumDetail(album.ID)(t.Context())
	if err != nil || detail.musicBrowse.Album.ArtKey != album.ID ||
		!detail.musicBrowse.Shelves[0].Numbered || detail.entries[detail.musicBrowse.Nav].row.Title != track.Title {
		t.Fatal("album detail did not include cover and track number")
	}
	frame := image.NewRGBA(display.Bounds())
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 10)}
	actions := make(chan input.Action, 2)
	done := make(chan error, 1)
	go func() {
		_, err := (catalogContext{display: screen, frame: frame, actions: actions}).
			run(t.Context(), album.Name, m.albumDetail(album.ID))
		done <- err
	}()
	screen.waitForPage(t)
	pixel := image.Pt(theme.Left+theme.MusicAlbumCoverSize/2, theme.MusicBrowseTop+theme.MusicAlbumCoverSize/2)
	waitFor(t, "decoded JPEG in the album cover panel", func() bool {
		ink := screen.Snapshot(image.Rectangle{Min: pixel, Max: pixel.Add(image.Pt(1, 1))}).RGBAAt(pixel.X, pixel.Y)
		return ink.R > 240 && ink.G < 10 && ink.B < 10
	})
	actions <- input.Action{Kind: input.Down}
	actions <- input.Action{Kind: input.OK}
	select {
	case req := <-played:
		if len(req.Tracks) != 1 || req.Tracks[0] != track.ID || req.Index != 0 {
			t.Fatalf("Play sent %+v", req)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("album track did not start playing")
	}
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
