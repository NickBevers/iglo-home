package mpv

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
)

func TestTapSeekTargets(t *testing.T) {
	for _, direction := range []int{1, -1} {
		var seek tapSeek
		for i, step := range []int{10, 30, 60, 120, 180, 240} {
			want := direction * step
			jump := seek.tap(300.25+float64(i), direction)
			if jump != want || seek.target(jump, 600) != 300.25+float64(want) {
				t.Fatalf("tap %d selected jump %d and target %v", i+1, jump, seek.target(jump, 600))
			}
		}
	}
	var seek tapSeek
	seek.tap(15.25, 1)
	if target := seek.target(240, 150.25); target != 150.25 {
		t.Fatalf("past-end target = %v", target)
	}
	if jump := seek.tap(8.25, -1); jump != -10 || seek.target(jump, 100) != 0 {
		t.Fatalf("changing direction selected jump %d and target %v", jump, seek.target(jump, 100))
	}
}

func TestTapBurstsSeekOnceAndTimelineDismiss(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client, server := net.Pipe()
	s := newSession(client, nil)
	defer s.close()
	defer server.Close()
	s.loaded = true
	s.timeline.position = 21.25
	actions := make(chan input.Action, 8)
	commands := make(chan any, 16)
	done := make(chan error, 1)
	go func() {
		decoder, encoder := json.NewDecoder(server), json.NewEncoder(server)
		for {
			var wire struct {
				Arguments any   `json:"command"`
				RequestID int64 `json:"request_id"`
			}
			if decoder.Decode(&wire) != nil {
				return
			}
			commands <- wire.Arguments
			if encoder.Encode(message{RequestID: wire.RequestID, Error: "success"}) != nil {
				return
			}
		}
	}()
	go func() { done <- s.play(ctx, actions) }()
	next := func() any {
		t.Helper()
		select {
		case command := <-commands:
			return command
		case <-ctx.Done():
			t.Fatal("no command from playback")
			return nil
		}
	}
	expectOverlay := func(format, label string) {
		t.Helper()
		got, ok := next().(map[string]any)
		if !ok || got["format"] != format || !strings.Contains(got["data"].(string), label) {
			t.Fatalf("expected %s overlay containing %q", format, label)
		}
	}
	send := func(kind input.Kind) { actions <- input.Action{Kind: kind} }
	send(input.Right)
	expectOverlay("ass-events", "+10 s")
	actions <- input.Action{Kind: input.Right, Repeat: true}
	send(input.Right)
	expectOverlay("ass-events", "+30 s")
	send(input.Right)
	expectOverlay("ass-events", "+1:00")
	send(input.Down)
	expectOverlay("none", "")
	if got := next(); !reflect.DeepEqual(got, []any{"no-osd", "seek", 81.25, "absolute+exact"}) {
		t.Fatalf("a burst must issue one exact seek to 81.25, got %v", got)
	}
	send(input.Left)
	expectOverlay("ass-events", "-10 s")
	send(input.Left)
	expectOverlay("ass-events", "-30 s")
	send(input.Down)
	expectOverlay("none", "")
	if got := next(); !reflect.DeepEqual(got, []any{"no-osd", "seek", 51.25, "absolute+exact"}) {
		t.Fatalf("a backward burst must issue one exact seek to 51.25, got %v", got)
	}
	send(input.Up)
	expectOverlay("ass-events", "0:51")
	send(input.Up)
	expectOverlay("none", "")
	send(input.Up)
	expectOverlay("ass-events", "0:51")
	send(input.Back)
	expectOverlay("none", "")
	send(input.Back)
	if got := next(); !reflect.DeepEqual(got, []any{"stop"}) {
		t.Fatalf("Back with the timeline closed must stop playback, got %v", got)
	}
	close(actions)
	cancel()
	<-done
}
