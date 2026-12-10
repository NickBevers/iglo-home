package mpv

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	commandTimeout  = 3 * time.Second
	loadTimeout     = 30 * time.Second
	stopTimeout     = time.Second
	seekSeconds     = 10
	longSeekSeconds = 60
)

var (
	errConnectionClosed = errors.New("mpv closed its control connection")
	errCommandRejected  = errors.New("mpv rejected command")
)

type message struct {
	RequestID int64           `json:"request_id"`
	Error     string          `json:"error"`
	Event     EventKind       `json:"event"`
	Name      string          `json:"name"`
	Data      json.RawMessage `json:"data"`
	Reason    string          `json:"reason"`
}

type command struct {
	Arguments []any `json:"command"`
	RequestID int64 `json:"request_id"`
}

// JSON messages, loadfile arguments, and event names checked against mpv
// 0.40.0 DOCS/man/ipc.rst and DOCS/man/input.rst on 2026-12-10.
type session struct {
	conn     net.Conn
	messages chan message
	closed   chan struct{}
	drained  chan struct{}
	encoder  *json.Encoder
	notify   func(Event)

	nextID    int64
	loaded    bool
	ended     bool
	endReason string
	timeline  timelineOverlay
}

func newSession(conn net.Conn, notify func(Event)) *session {
	s := &session{
		conn:     conn,
		messages: make(chan message, 8),
		closed:   make(chan struct{}),
		drained:  make(chan struct{}),
		encoder:  json.NewEncoder(conn),
		notify:   notify,
	}
	go s.read()
	return s
}

func (s *session) read() {
	defer close(s.drained)
	defer close(s.messages)
	scanner := bufio.NewScanner(s.conn)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var m message
		if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
			return
		}
		select {
		case s.messages <- m:
		case <-s.closed:
			return
		}
	}
}

func (s *session) close() {
	// Give mpv a chance to release its renderer before process.stop escalates.
	_ = s.conn.SetWriteDeadline(time.Now().Add(250 * time.Millisecond))
	_ = s.encoder.Encode(command{[]any{"quit"}, s.nextID + 1})
	close(s.closed)
	_ = s.conn.Close()
	<-s.drained
}

func (s *session) dispatch(m message) {
	event := Event{Kind: m.Event}
	switch m.Event {
	case FileLoaded:
		s.loaded = true
	case EndFile:
		event.Reason = m.Reason
		if m.Reason != "redirect" {
			s.ended, s.endReason = true, m.Reason
		}
	case PropertyChanged:
		event.Property, event.Data = m.Name, m.Data
		s.timeline.observe(m.Name, m.Data)
	default:
		return
	}
	if s.notify != nil {
		s.notify(event)
	}
}

func (s *session) call(ctx context.Context, args ...any) error {
	return s.callCommand(ctx, args[0].(string), args)
}

func (s *session) callCommand(ctx context.Context, name string, args any) error {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	if err := s.conn.SetWriteDeadline(deadline); err != nil {
		return errConnectionClosed
	}
	s.nextID++
	if err := s.encoder.Encode(struct {
		Arguments any   `json:"command"`
		RequestID int64 `json:"request_id"`
	}{args, s.nextID}); err != nil {
		return errConnectionClosed
	}

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for mpv command %s: %w", name, ctx.Err())
		case m, ok := <-s.messages:
			if !ok {
				return errConnectionClosed
			}
			if m.RequestID == s.nextID {
				if m.Error != "success" {
					return fmt.Errorf("%w: %s", errCommandRejected, name)
				}
				return nil
			}
			s.dispatch(m)
		}
	}
}

func (s *session) prepare(ctx context.Context, request Request, headers []string) error {
	if len(headers) != 0 {
		// This player process only opens one source. A native string list
		// keeps header commas and other punctuation out of the option parser.
		if err := s.call(ctx, "set_property", "options/http-header-fields", headers); err != nil {
			return err
		}
	}
	for i, property := range []string{"time-pos", "pause", "duration", "track-list"} {
		if err := s.call(ctx, "observe_property", i+1, property); err != nil {
			return err
		}
	}
	return s.call(ctx, "loadfile", request.Source, "replace", -1, request.options())
}

func (s *session) play(ctx context.Context, actions <-chan input.Action) error {
	load := time.NewTimer(loadTimeout)
	defer load.Stop()
	loadAlarm := load.C
	timeline := time.NewTimer(theme.PlaybackVisibility)
	timeline.Stop()
	defer timeline.Stop()
	var hideAt <-chan time.Time
	for !s.ended {
		if s.loaded && loadAlarm != nil {
			load.Stop()
			loadAlarm = nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-hideAt:
			hideAt = nil
			s.hideTimeline(ctx)
		case <-loadAlarm:
			return errors.New("timed out waiting for mpv to load the media")
		case m, ok := <-s.messages:
			if !ok {
				return errConnectionClosed
			}
			s.dispatch(m)
		case action, ok := <-actions:
			if !ok {
				actions = nil
				continue
			}
			switch action.Kind {
			case input.Back, input.Home, input.Stop:
				return s.stopPlayback(ctx)
			default:
				args, jump := control(action.Kind)
				if !s.loaded || (len(args) == 0 && action.Kind != input.Up) {
					continue
				}
				if len(args) != 0 {
					if err := s.call(ctx, args...); err != nil {
						if !errors.Is(err, errCommandRejected) {
							return err
						}
						jump = 0
					}
				}
				s.timeline.state.Jump = jump
				timeline.Reset(theme.PlaybackVisibility)
				hideAt = timeline.C
			}
		}
		if hideAt != nil && !s.ended {
			if err := s.drawTimeline(ctx); err != nil {
				timeline.Stop()
				hideAt = nil
				_ = s.call(ctx, "show-progress")
			}
		}
	}
	if s.endReason == "error" {
		return errors.New("mpv could not play the media")
	}
	return nil
}

func (s *session) stopPlayback(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()
	if err := s.call(ctx, "stop"); err != nil {
		return nil
	}
	// Drain the end event and any position updates before closing the socket.
	for !s.ended {
		select {
		case <-ctx.Done():
			return nil
		case m, ok := <-s.messages:
			if !ok {
				return nil
			}
			s.dispatch(m)
		}
	}
	return nil
}

func control(kind input.Kind) (args []any, jump int) {
	switch kind {
	case input.OK, input.PlayPause:
		return []any{"cycle", "pause"}, 0
	case input.Left:
		jump = -seekSeconds
	case input.Right:
		jump = seekSeconds
	case input.Previous:
		jump = -longSeekSeconds
	case input.Next:
		jump = longSeekSeconds
	}
	if jump == 0 {
		return nil, 0
	}
	return []any{"no-osd", "seek", jump, "relative"}, jump
}
