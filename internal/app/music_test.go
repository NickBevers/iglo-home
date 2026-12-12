package app

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-music/api"
)

func TestMusicOpensWithPlayPauseFocused(t *testing.T) {
	var playing atomic.Bool
	playing.Store(true)
	toggles := make(chan bool, 2)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		state := api.Paused
		if playing.Load() {
			state = api.Playing
		}
		_ = json.NewEncoder(w).Encode(api.PlayerState{State: state, Track: &api.Track{Title: "Aria", Duration: 120}})
	})
	mux.HandleFunc("POST /api/toggle", func(w http.ResponseWriter, _ *http.Request) {
		next := !playing.Load()
		playing.Store(next)
		toggles <- next
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client, err := music.New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	actions := make(chan input.Action, 2)
	screen := imagedisplay.New()
	done := make(chan error, 1)
	frame := image.NewRGBA(display.Bounds())
	go func() {
		_, err := (catalogContext{display: screen, frame: frame, actions: actions}).run(ctx, "Music", (musicScreen{client}).nowPlaying)
		done <- err
	}()
	x := theme.MusicPanelLeft + theme.MusicControlSize + theme.MusicControlGap + theme.MusicControlSize/2
	y := theme.MusicControlsY
	point := image.Rect(x, y, x+1, y+1)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
ready:
	for {
		select {
		case err := <-done:
			t.Fatalf("music screen exited before focus appeared: %v", err)
		case <-ctx.Done():
			t.Fatal("Play/Pause did not receive focus on entry")
		case <-ticker.C:
			if screen.Snapshot(point).RGBAAt(x, y) == theme.MusicText {
				break ready
			}
		}
	}
	for _, want := range []bool{false, true} {
		actions <- input.Action{Kind: input.OK}
		select {
		case got := <-toggles:
			if got != want {
				t.Fatalf("playback after OK = %v, want %v", got, want)
			}
		case <-ctx.Done():
			t.Fatal("OK did not toggle playback")
		}
	}
	actions <- input.Action{Kind: input.Back}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("Back did not leave the music screen")
	}
}

func TestMusicOpensLibraryWhenIdleAndGoesToPlayerAfterSong(t *testing.T) {
	var playing atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		state := api.Paused
		if playing.Load() {
			state = api.Playing
		}
		_ = json.NewEncoder(w).Encode(api.PlayerState{State: state, Track: &api.Track{ID: "song", Title: "Aria", Duration: 120}})
	})
	mux.HandleFunc("GET /library/api/tracks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.Track{{ID: "song", Title: "Aria", Duration: 120}})
	})
	mux.HandleFunc("GET /library/api/albums", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.Album{{ID: "album", Name: "Goldberg Variations"}})
	})
	mux.HandleFunc("GET /library/api/playlists", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.Playlist{{Name: "Piano"}})
	})
	mux.HandleFunc("POST /api/play", func(w http.ResponseWriter, r *http.Request) {
		var req api.PlayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Tracks) != 1 || req.Tracks[0] != "song" {
			t.Errorf("unexpected play request %+v, %v", req, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		playing.Store(true)
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client, err := music.New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 8)}
	actions := make(chan input.Action, 4)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	m := musicScreen{client}
	page, err := m.entry(ctx)
	if err != nil || page.musicBrowse == nil || len(page.musicBrowse.Shelves) != 3 || page.entries[page.initialFocus].row.Title != "Aria" {
		t.Fatalf("idle Music did not open on a song shelf: %+v, %v", page, err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions}).run(ctx, "Music", m.entry)
		done <- err
	}()
	screen.waitForPage(t)
	actions <- input.Action{Kind: input.OK}
	x := theme.MusicPanelLeft + theme.MusicControlSize + theme.MusicControlGap + theme.MusicControlSize/2
	y := theme.MusicControlsY
	waitFor(t, "Now playing controls after selecting a track", func() bool {
		return playing.Load() && screen.Snapshot(image.Rect(x, y, x+1, y+1)).RGBAAt(x, y) == theme.MusicText
	})
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	page, err = m.entry(ctx)
	if err != nil || page.player == nil || !page.player.Playing {
		t.Fatalf("active Music did not open on Now playing: %+v, %v", page, err)
	}
}
