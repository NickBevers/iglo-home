package mpv

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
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
	idle       pausedIdle
	tracks     *Tracks
	from, end  float64
}

// seekEndMargin keeps a seek this far before End. Reaching End after a
// seek then takes real playback, not a jump.
const seekEndMargin = 2.0

// bounded reports whether seeks have an interval to stay in.
func (s *session) bounded() bool { return s.from > 0 || s.end > 0 }

// clamp keeps a seek target inside the item's interval.
func (s *session) clamp(target float64) float64 {
	if s.end > 0 {
		target = min(target, max(s.from, s.end-seekEndMargin))
	}
	return max(target, s.from)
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
		// the same event, so callers get it as PlaybackStarted only once.
		// Later ones are SeekLanded.
		if s.started {
			event.Kind = SeekLanded
			break
		}
		s.started = true
		if s.validateStart != nil {
			return
		}
	case Seek:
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
func (s *session) validateHDRDecoder(ctx context.Context, signal display.HDRSignal) error {
	data, err := s.reply(ctx, "get_property", []any{"get_property", "hwdec-current"})
	if err != nil {
		return err
	}
	var decoder string
	if err := json.Unmarshal(data, &decoder); err != nil || decoder != "drm" {
		return errors.New("HDR scanout needs the DRM hardware decoder")
	}
	if signal == display.HLG {
		data, err := s.reply(ctx, "get_property", []any{"get_property", "video-params/gamma"})
		if err != nil {
			return err
		}
		var gamma string
		if err := json.Unmarshal(data, &gamma); err != nil || gamma != "hlg" {
			return errors.New("HLG scanout needs HLG video")
		}
	}
	return nil
}

func (s *session) prepare(ctx context.Context, request Request, headers []string) error {
	if len(headers) != 0 {
		// This player process only opens one source. A native string list
		// keeps header commas and other punctuation out of the option parser.
		// FFmpeg keeps these headers across HTTP redirects, also to another
		// host. Request.NoRedirects says what this player does about that.
		if err := s.call(ctx, "set_property", "options/http-header-fields", headers); err != nil {
			return err
		}
	}
	for i, property := range []string{"time-pos", "pause", "duration", "track-list"} {
		if err := s.call(ctx, "observe_property", i+1, property); err != nil {
			return err
		}
	}
	s.timeline.state.Title = request.Loading.Title
	s.tracks = request.Tracks
	s.from, s.end = request.From.Seconds(), request.End.Seconds()
	return s.call(ctx, "loadfile", request.Source, "replace", -1, request.options())
}

// mpvTrack holds the track-list fields of mpv 0.40.0, checked in
// DOCS/man/input.rst on 2026-12-12.
type mpvTrack struct {
	ID              int    `json:"id"`
	Type            string `json:"type"`
	External        bool   `json:"external"`
	Filename        string `json:"external-filename"`
	Title           string `json:"title"`
	Language        string `json:"lang"`
	Selected        bool   `json:"selected"`
	Selection       int    `json:"main-selection"`
	Forced          bool   `json:"forced"`
	HearingImpaired bool   `json:"hearing-impaired"`
	ChannelCount    int    `json:"demux-channel-count"`
}

// applyTracks selects tracks by the IDs mpv lists. Embedded tracks come
// first, so a slow or failed sub-add can't cost the audio choice. sub-add
// in mpv 0.40.0 returns no track ID, so the external subtitle's ID comes
// from track-list by its URL. Only a closed connection is an error here.
func (s *session) applyTracks(ctx context.Context) error {
	tracks := s.tracks
	s.tracks = nil
	if tracks == nil {
		return nil
	}
	list, err := s.trackList(ctx)
	if err != nil {
		return fatal(err)
	}
	pick := func(kind string, order *int) int {
		if order == nil {
			return 0
		}
		seen := 0
		for _, track := range list {
			if track.Type != kind || track.External {
				continue
			}
			if seen == *order {
				return track.ID
			}
			seen++
		}
		return 0
	}
	if id := pick("audio", tracks.AudioOrder); id > 0 {
		if err := s.call(ctx, "set_property", "aid", id); fatal(err) != nil {
			return err
		}
	}
	if id := pick("sub", tracks.SubtitleOrder); id > 0 && tracks.SelectSubtitle == "" {
		if err := s.call(ctx, "set_property", "sid", id); fatal(err) != nil {
			return err
		}
	}
	added := false
	for _, address := range tracks.ExternalSubtitles {
		err := s.call(ctx, "sub-add", address, "auto")
		if fatal(err) != nil {
			return err
		}
		added = added || err == nil
	}
	if !added || tracks.SelectSubtitle == "" {
		return nil
	}
	if list, err = s.trackList(ctx); err != nil {
		return fatal(err)
	}
	for _, track := range list {
		if track.Type == "sub" && track.External && track.Filename == tracks.SelectSubtitle {
			return fatal(s.call(ctx, "set_property", "sid", track.ID))
		}
	}
	return nil
}

func (s *session) trackList(ctx context.Context) ([]mpvTrack, error) {
	data, err := s.reply(ctx, "get_property", []any{"get_property", "track-list"})
	if err != nil {
		return nil, err
	}
	var list []mpvTrack
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, errCommandRejected
	}
	return list, nil
}

// fatal keeps only the errors that end playback: a lost connection to mpv.
// A rejected or slow track command leaves playback running.
func fatal(err error) error {
	if errors.Is(err, errConnectionClosed) {
		return err
	}
	return nil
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
		if s.timeline.settings.open {
			return
		}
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
	defer s.clearIdle(ctx)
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
		s.syncIdle(ctx)
		if (s.started || (s.loaded && !s.cancelOnOK)) && loadAlarm != nil {
			load.Stop()
			loadAlarm = nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.idle.tick:
			s.drawIdle(ctx)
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
			if s.loaded && s.tracks != nil {
				if err := s.applyTracks(ctx); err != nil {
					return err
				}
			}
		case action, ok := <-actions:
			if !ok {
				actions = nil
				continue
			}
			if s.wakeIdle(ctx, action) {
				continue
			}
			if action.Kind == input.Home {
				return s.returnHome(ctx)
			}
			if s.cancelOnOK && !s.started {
				switch action.Kind {
				case input.OK, input.Back, input.Stop:
					return s.stopPlayback(ctx)
				}
				continue
			}
			if action.Kind == input.Stop {
				return s.stopPlayback(ctx)
			}
			menu := &s.timeline.settings
			if menu.open && action.Kind != input.PlayPause {
				switch {
				case action.Kind == input.Back || action.Kind == input.Menu:
					if !action.Repeat {
						menu.end()
						show()
					}
				case s.timeline.homeFocused:
					if action.Kind == input.OK && !action.Repeat {
						return s.returnHome(ctx)
					}
					if action.Kind == input.Down {
						s.timeline.homeFocused = false
					}
				case menu.focus == 0 && action.Kind == input.Up && !action.Repeat:
					s.timeline.homeFocused = true
				default:
					if err := s.changePlaybackSettings(ctx, action); err != nil {
						return err
					}
				}
				break
			}
			if action.Kind == input.Back {
				if hideAt == nil {
					return s.stopPlayback(ctx)
				}
				hide()
				continue
			}
			if !s.loaded {
				continue
			}
			switch action.Kind {
			case input.Up, input.Menu:
				if action.Repeat {
					continue
				}
				if hideAt != nil || action.Kind == input.Menu {
					visibility.Stop()
					hideAt = nil
					clearFeedback()
					s.timeline.homeFocused = false
					menu.begin()
				} else {
					if !s.timeline.preview {
						s.timeline.state.Jump = 0
					}
					show()
				}
			case input.Down:
				hide()
			case input.Left, input.Right:
				if action.Repeat && !action.PossibleTap {
					continue
				}
				direction := 1
				if action.Kind == input.Left {
					direction = -1
				}
				jump := burst.tap(s.timeline.position, direction)
				s.timeline.target = s.clamp(burst.target(jump, s.timeline.duration))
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
				if jump != 0 && s.bounded() {
					// A relative seek could leave the item's interval.
					args = []any{"no-osd", "seek", s.clamp(s.timeline.position + float64(jump)), "absolute+exact"}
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
		if (hideAt != nil || s.timeline.settings.open) && !s.ended {
			if err := s.drawTimeline(ctx); err != nil {
				visibility.Stop()
				hideAt = nil
				s.timeline.settings.end()
				_ = s.call(ctx, "show-progress")
			}
		}
	}
	if s.endReason == "error" {
		return errors.New("mpv could not play the media")
	}
	return nil
}

func (s *session) returnHome(ctx context.Context) error {
	if s.notify != nil {
		s.notify(Event{Kind: ReturningHome})
	}
	return s.stopPlayback(ctx)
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
