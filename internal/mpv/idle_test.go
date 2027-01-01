package mpv

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/idle"
)

func TestPausedIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		client, server := net.Pipe()
		s := newSession(client, nil)
		defer s.close()
		defer server.Close()
		done := make(chan struct{})
		defer func() { cancel(); <-done }()
		s.started, s.loaded = true, true
		s.idle.level, s.idle.deep = oledcare.Strong, true
		actions := make(chan input.Action)
		commands := make(chan any, 32)
		go func() {
			dec, enc := json.NewDecoder(server), json.NewEncoder(server)
			for {
				var req struct {
					Arguments any   `json:"command"`
					ID        int64 `json:"request_id"`
				}
				if dec.Decode(&req) != nil {
					return
				}
				commands <- req.Arguments
				if reflect.DeepEqual(req.Arguments, []any{"cycle", "pause"}) {
					_ = enc.Encode(message{Event: PropertyChanged, Name: "pause", Data: json.RawMessage("false")})
				}
				if enc.Encode(message{RequestID: req.ID, Error: "success"}) != nil {
					return
				}
			}
		}()
		go func() { defer close(done); _ = s.play(ctx, actions) }()
		pause := func(value string) {
			s.messages <- message{Event: PropertyChanged, Name: "pause", Data: json.RawMessage(value)}
			synctest.Wait()
		}
		advance := func(d time.Duration) {
			time.Sleep(d)
			synctest.Wait()
		}
		expectCover := func(data string) {
			t.Helper()
			if len(commands) == 0 {
				t.Fatal("missing overlay command")
			}
			next := <-commands
			cmd, ok := next.(map[string]any)
			if !ok || cmd["id"] != float64(idleID) || cmd["data"] != data || (data == "" && cmd["format"] != "none") || (data != "" && cmd["z"] != float64(1)) {
				t.Fatalf("unexpected overlay %v", next)
			}
		}
		advance(6 * time.Minute)
		pause("true")
		advance(theme.OLEDIdleDelay - time.Second)
		actions <- input.Action{Kind: input.Down}
		advance(theme.OLEDIdleDelay - time.Second)
		if len(commands) != 0 {
			t.Fatalf("dimmed while watching or using controls: %v", <-commands)
		}
		advance(time.Second)
		expectCover(idle.Dim(25))
		advance(theme.OLEDDeepDelay - theme.OLEDIdleDelay)
		expectCover(idle.Deep(0))
		advance(theme.OLEDMoveInterval)
		expectCover(idle.Deep(1))
		actions <- input.Action{Kind: input.Back}
		actions <- input.Action{Kind: input.Back, Repeat: true}
		synctest.Wait()
		expectCover("")
		advance(theme.OLEDIdleDelay)
		expectCover(idle.Dim(25))
		pause("false")
		expectCover("")
		pause("true")
		advance(theme.OLEDIdleDelay)
		expectCover(idle.Dim(25))
		actions <- input.Action{Kind: input.OK}
		synctest.Wait()
		expectCover("")
		if len(commands) == 0 || !reflect.DeepEqual(<-commands, []any{"cycle", "pause"}) || s.timeline.state.Paused {
			t.Fatal("center did not resume after clearing cover")
		}
	})
}

func TestIdleSettingsAndWake(t *testing.T) {
	ctx := t.Context()
	s := &session{}
	s.timeline.state.Paused = true
	s.idle.level = oledcare.Light
	s.syncIdle(ctx)
	if s.idle.tick != nil {
		t.Error("timer active during HDR startup")
	}
	s.started = true
	s.idle.level = oledcare.Off
	s.syncIdle(ctx)
	if s.idle.tick != nil {
		t.Error("timer active while off")
	}
	s.idle.deep = true
	s.syncIdle(ctx)
	if s.idle.tick == nil {
		t.Error("independent deep idle timer missing")
	}
	s.clearIdle(ctx)
	s.timeline.settings.open = true
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	s.idle.visible = true
	if !s.wakeIdle(canceled, input.Action{Kind: input.HomeHeld}) || !s.idle.visible {
		t.Error("a held Home woke the picture")
	}
	for _, kind := range []input.Kind{input.OK, input.Left, input.Right, input.Down, input.Up, input.Menu, input.Back, input.Home, input.Stop, input.PlayPause} {
		s.idle.visible = true
		if got := s.wakeIdle(canceled, input.Action{Kind: kind}); got != (kind != input.Home && kind != input.Stop && kind != input.PlayPause) {
			t.Errorf("wake consumed %s = %v", kind, got)
		}
	}
}

func TestIdleRemovalFallback(t *testing.T) {
	client, server := net.Pipe()
	s := newSession(client, nil)
	defer s.close()
	defer server.Close()
	result := make(chan bool, 1)
	go func() {
		dec, enc := json.NewDecoder(server), json.NewEncoder(server)
		for _, format := range []string{"none", "ass-events"} {
			var req struct {
				Args map[string]any `json:"command"`
				ID   int64          `json:"request_id"`
			}
			if dec.Decode(&req) != nil || req.Args["id"] != float64(idleID) || req.Args["format"] != format || req.Args["data"] != "" {
				result <- false
				return
			}
			reply := "success"
			if format == "none" {
				reply = "error"
			}
			_ = enc.Encode(message{RequestID: req.ID, Error: reply})
		}
		result <- true
	}()
	s.idle.visible = true
	s.clearIdle(t.Context())
	server.Close()
	if !<-result {
		t.Fatal("failed removal did not replace the cover")
	}
}
