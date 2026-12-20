package mpv

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestMusicBackdropLoopsWithoutTakingAudio(t *testing.T) {
	player := &Player{DRM: true, SDRVideoOverlay: true}
	args := player.musicBackdropArguments("/tmp/iglo-test-ipc")
	for _, option := range []string{"--loop-file=inf", "--aid=no", "--sid=no", "--osc=no", "--gpu-hwdec-interop=drmprime-overlay"} {
		if !slices.Contains(args, option) {
			t.Errorf("missing backdrop option %s", option)
		}
	}
}

func TestMusicBackdropPausesWithMusicAndCancelsPlayingIdle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client, server := net.Pipe()
	defer server.Close()
	s := newSession(client, nil)
	defer s.close()
	s.started = true
	s.idle.level, s.idle.deep = oledcare.Strong, true
	s.idle.since = time.Now().Add(-theme.OLEDDeepDelay)
	s.idle.schedule(0)

	received := make(chan []any, 8)
	go func() {
		decoder, encoder := json.NewDecoder(server), json.NewEncoder(server)
		for {
			var wire command
			if decoder.Decode(&wire) != nil {
				return
			}
			received <- wire.Arguments
			if encoder.Encode(message{RequestID: wire.RequestID, Error: "success"}) != nil {
				return
			}
		}
	}()
	updates := make(chan MusicBackdropState, 1)
	done := make(chan error, 1)
	go func() { done <- s.playMusicBackdrop(ctx, updates) }()
	for _, paused := range []bool{true, false} {
		updates <- MusicBackdropState{Playing: !paused}
		select {
		case got := <-received:
			if !reflect.DeepEqual(got, []any{"set_property", "pause", paused}) {
				t.Fatalf("unexpected command while changing pause: %v", got)
			}
		case <-ctx.Done():
			t.Fatal("no pause command")
		}
	}
	close(updates)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(received) != 0 {
		t.Fatal("the backdrop drew an idle overlay while music was playing")
	}
}
