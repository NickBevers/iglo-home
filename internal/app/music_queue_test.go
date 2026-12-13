package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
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
