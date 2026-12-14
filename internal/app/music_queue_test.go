package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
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

func TestMusicQueueControlsFollowLiveState(t *testing.T) {
	modes := make(chan api.Repeat, 3)
	shuffle := make(chan bool, 1)
	track := api.Track{ID: "one", Title: "One", Duration: 203}
	mux := http.NewServeMux()
	state := api.PlayerState{State: api.Paused, Track: &track, Index: 0, Queue: []api.Track{track}, Repeat: api.RepeatOff}
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(state)
	})
	mux.HandleFunc("POST /api/shuffle", func(w http.ResponseWriter, req *http.Request) {
		var action api.ShuffleRequest
		if err := json.NewDecoder(req.Body).Decode(&action); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		state.Shuffle = action.On
		shuffle <- action.On
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/repeat", func(w http.ResponseWriter, req *http.Request) {
		var action api.RepeatRequest
		if err := json.NewDecoder(req.Body).Decode(&action); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		state.Repeat = action.Mode
		modes <- action.Mode
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client, err := music.New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	m := musicScreen{client}
	page, err := m.queue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	layout := page.musicBrowse
	count := len(page.entries)
	if page.initialFocus != layout.Queue.Current || layout.Queue.Playing || page.entries[page.initialFocus].row.Summary != "3:23" {
		t.Fatalf("unexpected paused queue: %+v", layout.Queue)
	}
	layout.BodyFocus = page.initialFocus
	shuffleFocus := layout.Move(count, page.initialFocus, input.Up)
	repeatFocus := layout.Move(count, shuffleFocus, input.Right)
	if page.entries[shuffleFocus].row.Title != "Shuffle" || page.entries[repeatFocus].row.Title != "Repeat" || layout.Move(count, repeatFocus, input.Down) != page.initialFocus {
		t.Fatal("queue controls are unreachable or lost the selected track")
	}
	if err := page.entries[shuffleFocus].run(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if !<-shuffle {
		t.Fatal("Shuffle did not toggle on")
	}
	for _, want := range []api.Repeat{api.RepeatAll, api.RepeatOne, api.RepeatOff} {
		if err := page.entries[repeatFocus].run(ctx, nil); err != nil {
			t.Fatal(err)
		}
		if got := <-modes; got != want {
			t.Fatalf("repeat = %q, want %q", got, want)
		}
		updated, err := m.queue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if q := updated.musicBrowse.Queue; q.RepeatOne != (want == api.RepeatOne) || q.Repeat != (want != api.RepeatOff) || !q.Shuffle {
			t.Fatalf("queue controls did not reflect the player response %+v", q)
		}
	}
}

func TestMusicQueueDrawerBackRestoresBothFocusPositions(t *testing.T) {
	t.Run("Player", func(t *testing.T) { checkQueueDrawer(t, false) })
	t.Run("Library", func(t *testing.T) { checkQueueDrawer(t, true) })
}

func checkQueueDrawer(t *testing.T, library bool) {
	tracks := []api.Track{
		{ID: "one", Title: "First Light", Artist: "Retrovision", Duration: 203},
		{ID: "two", Title: "Night Drive", Artist: "Retrovision", Duration: 184},
	}
	var cleared atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/queue/clear":
			if r.Method != http.MethodPost {
				t.Error("Expected a POST to clear the queue")
			}
			cleared.Store(true)
			w.WriteHeader(http.StatusNoContent)
			return
		case "/library/api/tracks":
			_ = json.NewEncoder(w).Encode(tracks)
			return
		case "/library/api/albums", "/library/api/playlists":
			_ = json.NewEncoder(w).Encode([]api.Album{})
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/api/state" {
			t.Errorf("Unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if cleared.Load() {
			_ = json.NewEncoder(w).Encode(api.PlayerState{})
			return
		}
		_ = json.NewEncoder(w).Encode(api.PlayerState{State: api.Playing, Track: &tracks[0], Index: 0, Queue: tracks})
	}))
	defer server.Close()
	client, err := music.New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	screen := imagedisplay.New()
	actions := make(chan input.Action, 2)
	done := make(chan error, 1)
	m := musicScreen{client}
	root := m.nowPlaying
	if library {
		root = m.library
	}
	go func() {
		_, err := (catalogContext{
			display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions,
			settings: func(context.Context) (bool, error) {
				t.Error("Drawer leaked focus to Settings")
				return false, nil
			},
		}).run(ctx, "Music", root)
		done <- err
	}()
	press := func(kind input.Kind) { actions <- input.Action{Kind: kind} }
	ring := func(label string, x, y int, ink color.RGBA) {
		t.Helper()
		waitFor(t, label, func() bool {
			return screen.Snapshot(image.Rect(x, y, x+1, y+1)).RGBAAt(x, y) == ink
		})
	}
	x := theme.MusicPanelLeft + theme.MusicControlSize + theme.MusicControlGap + theme.MusicControlSize/2
	first := theme.MusicQueueHeaderTop + theme.MusicQueueHeading
	second := first + theme.MusicBrowseSongHeight + theme.MusicBrowseGap
	if library {
		ring("Quick picks", theme.Left+theme.MusicControlSize, theme.MusicBrowseTop+theme.MusicBrowseHeading, theme.Focus)
		press(input.Up)
		press(input.Right)
		waitFor(t, "Library Queue shortcut", func() bool {
			area := image.Rect(theme.Left+theme.MusicLibraryWidth, theme.MusicBrowseTabsTop, theme.Left+2*theme.MusicLibraryWidth, theme.MusicBrowseTabsTop+1)
			row := screen.Snapshot(area)
			for x := area.Min.X; x < area.Max.X; x++ {
				if row.RGBAAt(x, area.Min.Y) == theme.Focus {
					return true
				}
			}
			return false
		})
	} else {
		ring("Play or pause", x, theme.MusicControlsY, theme.MusicText)
		press(input.Down)
		ring("Queue shortcut", x, theme.MusicShortcutTop, theme.MusicText)
	}
	underlay := image.Rect(0, 0, theme.Width, theme.MusicQueueTop)
	before := screen.Snapshot(underlay)
	press(input.OK)
	ring("First track", x, first, theme.Focus)
	ring("Sheet starts across the screen", 0, theme.MusicQueueTop, theme.MusicRangeTrack)
	shaded := screen.Snapshot(underlay)
	if bytes.Equal(before.Pix, shaded.Pix) {
		t.Fatal("The underlying screen should be dimmed")
	}
	press(input.Down)
	ring("Second track", x, second, theme.Focus)
	press(input.OK)
	ring("Play this track", x, theme.MusicQueueHeaderTop+theme.MusicQueueActionsHeading, theme.Focus)
	press(input.Up)
	press(input.Back)
	ring("Second track restored", x, second, theme.Focus)
	if !bytes.Equal(shaded.Pix, screen.Snapshot(underlay).Pix) {
		t.Fatal("Opening and closing the actions changed the underlying screen")
	}
	if library {
		press(input.Down)
		ring("Clear queue", x, second+theme.MusicBrowseSongHeight+theme.MusicBrowseGap, theme.Focus)
		press(input.OK)
		ring("Clear confirmation", x, theme.MusicQueueHeaderTop+theme.MusicQueueActionsHeading, theme.Focus)
		if cleared.Load() {
			t.Fatal("Clear must wait for confirmation")
		}
		press(input.OK)
		waitFor(t, "Queue cleared", cleared.Load)
		repeatX := theme.MusicQueueControlsRight - theme.MusicQueueControl/2
		ring("Repeat on the empty queue", repeatX, theme.MusicQueueHeaderTop, theme.Focus)
		press(input.Left)
		ring("Shuffle on the empty queue", repeatX-theme.MusicQueueControl-theme.MusicQueueGap, theme.MusicQueueHeaderTop, theme.Focus)
	}
	press(input.Back)
	waitFor(t, "Original focus and brightness", func() bool {
		return bytes.Equal(before.Pix, screen.Snapshot(underlay).Pix)
	})
	if !library {
		ring("Queue shortcut restored", x, theme.MusicShortcutTop, theme.MusicText)
	}
	press(input.Back)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("Back did not leave the player")
	}
}
