package mpv

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"strconv"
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
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	client, server := net.Pipe()
	s := newSession(client, nil)
	defer s.close()
	defer server.Close()
	s.loaded = true
	s.timeline.position = 21.25
	s.timeline.settings.observe(json.RawMessage(`[
		{"id":1,"type":"audio","lang":"eng","selected":true},
		{"id":2,"type":"audio","lang":"jpn"},
		{"id":1,"type":"sub","lang":"eng","title":"Full"},
		{"id":2,"type":"sub","lang":"eng","hearing-impaired":true}
	]`))
	actions := make(chan input.Action, 8)
	commands := make(chan any, 16)
	done := make(chan error, 1)
	go func() {
		decoder, encoder := json.NewDecoder(server), json.NewEncoder(server)
		paused := false
		for {
			var wire struct {
				Arguments any   `json:"command"`
				RequestID int64 `json:"request_id"`
			}
			if decoder.Decode(&wire) != nil {
				return
			}
			commands <- wire.Arguments
			if reflect.DeepEqual(wire.Arguments, []any{"cycle", "pause"}) {
				paused = !paused
				if encoder.Encode(message{Event: PropertyChanged, Name: "pause", Data: json.RawMessage(strconv.FormatBool(paused))}) != nil {
					return
				}
			}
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
	expectOverlay := func(format, label string) string {
		t.Helper()
		got, ok := next().(map[string]any)
		ass, _ := got["data"].(string)
		if !ok || got["format"] != format || !strings.Contains(ass, label) {
			t.Fatalf("expected %s overlay containing %q", format, label)
		}
		return ass
	}
	send := func(kind input.Kind) { actions <- input.Action{Kind: kind} }
	send(input.Right)
	expectOverlay("ass-events", "+10 s")
	actions <- input.Action{Kind: input.Right, Repeat: true}
	actions <- input.Action{Kind: input.Right, Repeat: true, PossibleTap: true}
	expectOverlay("ass-events", "+30 s")
	send(input.Right)
	expectOverlay("ass-events", "+1:00")
	time.Sleep(500 * time.Millisecond)
	send(input.Right)
	expectOverlay("ass-events", "+2:00")
	time.Sleep(500 * time.Millisecond)
	send(input.Right)
	expectOverlay("ass-events", "+3:00")
	send(input.Down)
	expectOverlay("none", "")
	if got := next(); !reflect.DeepEqual(got, []any{"no-osd", "seek", 201.25, "absolute+exact"}) {
		t.Fatalf("a burst must issue one exact seek to 201.25, got %v", got)
	}
	send(input.Left)
	expectOverlay("ass-events", "-10 s")
	actions <- input.Action{Kind: input.Left, Repeat: true, PossibleTap: true}
	expectOverlay("ass-events", "-30 s")
	send(input.Down)
	expectOverlay("none", "")
	if got := next(); !reflect.DeepEqual(got, []any{"no-osd", "seek", 171.25, "absolute+exact"}) {
		t.Fatalf("a backward burst must issue one exact seek to 171.25, got %v", got)
	}
	send(input.Up)
	expectOverlay("ass-events", "↑ Settings")
	send(input.Up)
	expectOverlay("ass-events", "Applies to this video")
	send(input.Down)
	expectOverlay("ass-events", "English · Full")
	send(input.OK)
	if got := next(); !reflect.DeepEqual(got, []any{"set_property", "sid", float64(1)}) {
		t.Fatalf("subtitle selection sent %v", got)
	}
	expectOverlay("ass-events", "Active")
	send(input.Right)
	expectOverlay("ass-events", "Japanese")
	send(input.Down)
	expectOverlay("ass-events", "Japanese")
	send(input.OK)
	if got := next(); !reflect.DeepEqual(got, []any{"set_property", "aid", float64(2)}) {
		t.Fatalf("audio selection sent %v", got)
	}
	expectOverlay("ass-events", "Active")
	send(input.Left)
	expectOverlay("ass-events", "English · Full")
	send(input.Up)
	expectOverlay("ass-events", "Off")
	send(input.OK)
	if got := next(); !reflect.DeepEqual(got, []any{"set_property", "sid", "no"}) {
		t.Fatalf("turning off subtitles sent %v", got)
	}
	expectOverlay("ass-events", "Active")
	send(input.Back)
	if ass := expectOverlay("ass-events", "↑ Settings"); strings.Contains(ass, "Applies to this video") {
		t.Fatal("Back should return to the timeline")
	}
	send(input.Back)
	expectOverlay("none", "")
	const circle = `\pos(902,482)`
	for _, symbol := range []string{`\pos(940,520)`, `\pos(945,520)`} {
		send(input.OK)
		if got := next(); !reflect.DeepEqual(got, []any{"cycle", "pause"}) {
			t.Fatalf("middle button must toggle playback, got %v", got)
		}
		if ass := expectOverlay("ass-events", circle); !strings.Contains(ass, symbol) {
			t.Fatalf("expected the matching play or pause symbol %q", symbol)
		}
	}
	if ass := expectOverlay("ass-events", "2:51"); strings.Contains(ass, circle) {
		t.Fatal("the central play/pause icon did not time out")
	}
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

func TestHomeActionInPlaybackSettings(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client, server := net.Pipe()
	goHome := make(chan struct{}, 1)
	s := newSession(client, func(event Event) {
		if event.Kind == ReturningHome {
			goHome <- struct{}{}
		}
	})
	defer s.close()
	defer server.Close()
	s.loaded = true
	s.timeline.settings.begin()
	actions := make(chan input.Action, 2)
	overlays := make(chan string, 1)
	stopped := make(chan struct{}, 1)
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
			reply := message{RequestID: wire.RequestID, Error: "success"}
			if encoder.Encode(reply) != nil {
				return
			}
			if overlay, ok := wire.Arguments.(map[string]any); ok {
				data, _ := overlay["data"].(string)
				overlays <- data
			}
			if reflect.DeepEqual(wire.Arguments, []any{"stop"}) {
				stopped <- struct{}{}
				_ = encoder.Encode(message{Event: EndFile, Reason: "stop"})
				return
			}
		}
	}()
	go func() { done <- s.play(ctx, actions) }()
	actions <- input.Action{Kind: input.Up}
	select {
	case ass := <-overlays:
		if !strings.Contains(ass, "OK goes home") {
			t.Fatal("Up did not focus Home")
		}
	case <-ctx.Done():
		t.Fatal("no playback settings overlay")
	}
	actions <- input.Action{Kind: input.OK}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("Home did not finish playback")
	}
	if len(stopped) == 0 || len(goHome) == 0 {
		t.Fatal("Home must stop playback and request the dashboard")
	}
}
