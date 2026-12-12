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
