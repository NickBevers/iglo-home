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
	conn          net.Conn
	messages      chan message
	closed        chan struct{}
	drained       chan struct{}
	encoder       *json.Encoder
	notify        func(Event)
	validateStart func(context.Context) error

	nextID     int64
	loaded     bool
	started    bool
	cancelOnOK bool
	ended      bool
	endReason  string
	timeline   timelineOverlay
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
	case PlaybackStarted:
		// mpv 0.40.0 input.rst, checked on 2026-12-11. Later seeks emit
		// the same event, so notify callers only on the first one.
		if s.started {
			return
		}
		s.started = true
		if s.validateStart != nil {
			return
		}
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
	_, err := s.reply(ctx, name, args)
	return err
}

func (s *session) reply(ctx context.Context, name string, args any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	if err := s.conn.SetWriteDeadline(deadline); err != nil {
		return nil, errConnectionClosed
	}
	s.nextID++
	if err := s.encoder.Encode(struct {
		Arguments any   `json:"command"`
		RequestID int64 `json:"request_id"`
	}{args, s.nextID}); err != nil {
		return nil, errConnectionClosed
	}

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for mpv command %s: %w", name, ctx.Err())
		case m, ok := <-s.messages:
			if !ok {
				return nil, errConnectionClosed
			}
			if m.RequestID == s.nextID {
				if m.Error != "success" {
					return nil, fmt.Errorf("%w: %s", errCommandRejected, name)
				}
				return m.Data, nil
			}
			s.dispatch(m)
		}
	}
}

// Checked against mpv 0.40.0 input.rst on 2026-12-11.
func (s *session) validateHDR10Decoder(ctx context.Context) error {
	data, err := s.reply(ctx, "get_property", []any{"get_property", "hwdec-current"})
	if err != nil {
		return err
	}
	var decoder string
	if err := json.Unmarshal(data, &decoder); err != nil || decoder != "drm" {
		return errors.New("HDR10 scanout needs the DRM hardware decoder")
	}
	return nil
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
	visibility := time.NewTimer(theme.PlaybackVisibility)
	visibility.Stop()
	defer visibility.Stop()
	var hideAt <-chan time.Time
	feedback := time.NewTimer(theme.PlaybackFeedbackTime)
	feedback.Stop()
	defer feedback.Stop()
	var feedbackAt <-chan time.Time
	clearFeedback := func() {
		feedback.Stop()
		feedbackAt = nil
		s.timeline.clearTransport()
	}
	show := func() {
		visibility.Reset(theme.PlaybackVisibility)
		hideAt = visibility.C
	}
	hide := func() {
		visibility.Stop()
		hideAt = nil
		clearFeedback()
		s.hideTimeline(ctx)
	}
	seekTimer := time.NewTimer(seekTapWindow)
	seekTimer.Stop()
	defer seekTimer.Stop()
	var seekAt <-chan time.Time
	var burst tapSeek
	for !s.ended {
		if s.started && s.validateStart != nil {
			if err := s.validateStart(ctx); err != nil {
				return err
			}
			s.validateStart = nil
			if s.notify != nil {
				s.notify(Event{Kind: PlaybackStarted})
			}
		}
		if (s.started || (s.loaded && !s.cancelOnOK)) && loadAlarm != nil {
			load.Stop()
			loadAlarm = nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-hideAt:
			hide()
		case <-feedbackAt:
			clearFeedback()
		case <-seekAt:
			seekAt = nil
			burst = tapSeek{}
			target := s.timeline.target
			// mpv 0.40.0 input.rst documents exact seeks and combined flags.
			// Checked on 2026-12-11.
			err := s.call(ctx, "no-osd", "seek", target, "absolute+exact")
			s.timeline.preview = false
			if err == nil {
				s.timeline.position = target
				s.timeline.state.Position = int(target)
			} else if errors.Is(err, errCommandRejected) {
				s.timeline.state.Jump = 0
			} else {
				return err
			}
			if hideAt != nil {
				show()
			}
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
			if s.cancelOnOK && !s.started {
				switch action.Kind {
				case input.OK, input.Back, input.Home, input.Stop:
					return s.stopPlayback(ctx)
				}
				continue
			}
			if action.Kind == input.Back && hideAt != nil {
				hide()
				continue
			}
			if action.Kind == input.Back || action.Kind == input.Home || action.Kind == input.Stop {
				return s.stopPlayback(ctx)
			}
			if !s.loaded {
				continue
			}
			switch action.Kind {
			case input.Up:
				if action.Repeat {
					continue
				}
				if hideAt != nil {
					hide()
				} else {
					if !s.timeline.preview {
						s.timeline.state.Jump = 0
					}
					show()
				}
			case input.Down:
				hide()
			case input.Left, input.Right:
				if action.Repeat {
					continue
				}
				direction := 1
				if action.Kind == input.Left {
					direction = -1
				}
				jump := burst.tap(s.timeline.position, direction)
				s.timeline.target = burst.target(jump, s.timeline.duration)
				s.timeline.preview = true
				s.timeline.state.Jump = jump
				seekTimer.Reset(seekTapWindow)
				seekAt = seekTimer.C
				show()
			default:
				args, jump := control(action.Kind)
				if len(args) == 0 {
					continue
				}
				if jump != 0 && seekAt != nil {
					seekTimer.Stop()
					seekAt = nil
					burst = tapSeek{}
					s.timeline.preview = false
				}
				wasPaused := s.timeline.state.Paused
				if err := s.call(ctx, args...); err != nil {
					if !errors.Is(err, errCommandRejected) {
						return err
					}
					jump = 0
				} else if action.Kind == input.OK || action.Kind == input.PlayPause {
					s.timeline.showTransport(wasPaused)
					feedback.Reset(theme.PlaybackFeedbackTime)
					feedbackAt = feedback.C
				}
				if !s.timeline.preview {
					s.timeline.state.Jump = jump
				}
				show()
			}
		}
		if hideAt != nil && !s.ended {
			if err := s.drawTimeline(ctx); err != nil {
				visibility.Stop()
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
	case input.Previous:
		jump = -longSeekSeconds
	case input.Next:
		jump = longSeekSeconds
	}
	if jump == 0 {
		return nil, 0
	}
	return []any{"no-osd", "seek", jump, "relative+exact"}, jump
}
