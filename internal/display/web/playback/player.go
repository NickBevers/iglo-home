// Package playback runs the optional browser preview player on loopback.
package playback

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
)

type Player struct {
	origin string
	mu     sync.Mutex
	active *session
}

type session struct {
	id, sourceKey string
	ctx           context.Context
	request       mpv.Request
	client        *http.Client
	events        chan event
	stream        sync.Mutex
	owner         atomic.Pointer[string]
}

type event struct {
	Kind     string  `json:"kind"`
	Position float64 `json:"position"`
}

func New(origin string) *Player {
	return &Player{origin: origin}
}

// Play presents one prepared title and reports the browser's progress through
// the same event interface as the TV player.
func (p *Player) Play(ctx context.Context, request mpv.Request, actions <-chan input.Action, notify func(mpv.Event)) error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return errors.New("Install FFmpeg to play video in the browser.")
	}
	client, err := sourceClient(request)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if client != nil {
		defer client.CloseIdleConnections()
	}
	current := &session{
		id: rand.Text(), sourceKey: rand.Text(), ctx: ctx, request: request,
		client: client, events: make(chan event, 16),
	}
	p.mu.Lock()
	if p.active != nil {
		p.mu.Unlock()
		return errors.New("A video is already playing in the browser.")
	}
	p.active = current
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.active = nil
		p.mu.Unlock()
	}()

	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	started := false
	emit := func(e mpv.Event) {
		if notify != nil {
			notify(e)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return errors.New("The browser did not start playing the video in time.")
		case action, ok := <-actions:
			if !ok || action.Kind == input.Back || action.Kind == input.Stop {
				return nil
			}
			if action.Kind == input.Home {
				emit(mpv.Event{Kind: mpv.ReturningHome})
				return nil
			}
		case e := <-current.events:
			switch e.Kind {
			case "back":
				return nil
			case "error":
				return errors.New("The browser could not play this video.")
			case "playing":
				if !started {
					timer.Stop()
					started = true
					emit(mpv.Event{Kind: mpv.PlaybackStarted})
				}
			}
			if started {
				if e.Kind == "seek" {
					emit(mpv.Event{Kind: mpv.Seek})
				}
				position, _ := json.Marshal(e.Position)
				emit(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos", Data: position})
			}
			switch e.Kind {
			case "playing":
				emit(mpv.Event{Kind: mpv.PropertyChanged, Property: "pause", Data: json.RawMessage("false")})
			case "seeked":
				emit(mpv.Event{Kind: mpv.SeekLanded})
			case "pause":
				emit(mpv.Event{Kind: mpv.PropertyChanged, Property: "pause", Data: json.RawMessage("true")})
			case "ended":
				emit(mpv.Event{Kind: mpv.EndFile, Reason: "eof"})
				return nil
			}
		}
	}
}

func (p *Player) current() *session {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.active
}

func (p *Player) state(w http.ResponseWriter, r *http.Request) {
	s := p.current()
	if s == nil || !s.isOwner(r.URL.Query().Get("tab")) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		ID       string  `json:"id"`
		Title    string  `json:"title"`
		Start    float64 `json:"start"`
		From     float64 `json:"from"`
		Duration float64 `json:"duration"`
	}{s.id, s.request.Loading.Title, s.request.Start.Seconds(), s.request.From.Seconds(), s.request.Duration.Seconds()})
}

func (s *session) isOwner(tab string) bool {
	owner := s.owner.Load()
	return owner == nil || *owner == tab
}

func (p *Player) receive(w http.ResponseWriter, r *http.Request) {
	s := p.current()
	if s == nil || s.id != r.PathValue("id") || !s.isOwner(r.URL.Query().Get("tab")) {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("X-Iglo-Request") != "1" {
		http.Error(w, "Missing request header", http.StatusForbidden)
		return
	}
	var e event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&e); err != nil ||
		e.Position < 0 || e.Position > 7*24*60*60 || math.IsNaN(e.Position) || math.IsInf(e.Position, 0) {
		http.Error(w, "Invalid playback event", http.StatusBadRequest)
		return
	}
	switch e.Kind {
	case "back", "error", "playing", "pause", "position", "seek", "seeked", "ended":
		select {
		case s.events <- e:
			w.WriteHeader(http.StatusNoContent)
		case <-s.ctx.Done():
			http.NotFound(w, r)
		case <-r.Context().Done():
		}
	default:
		http.Error(w, "Unknown playback event", http.StatusBadRequest)
	}
}
