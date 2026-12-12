package iglovideo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/video"
)

type AudioTrack struct {
	Index         int     `json:"index"`
	Codec         *string `json:"codec"`
	Channels      *int    `json:"channels"`
	Language      *string `json:"language"`
	Title         *string `json:"title"`
	Default       bool    `json:"default"`
	EmbeddedOrder *int    `json:"embedded_order"`
}

type SubtitleTrack struct {
	Index         int     `json:"index"`
	Source        string  `json:"source"`
	Format        *string `json:"format"`
	Language      *string `json:"language"`
	Title         *string `json:"title"`
	Default       bool    `json:"default"`
	Forced        bool    `json:"forced"`
	URL           *string `json:"url"`
	EmbeddedOrder *int    `json:"embedded_order"`
}

type Media struct {
	Container      *string         `json:"container"`
	DurationMS     *int64          `json:"duration_ms"`
	Video          *VideoStream    `json:"video"`
	AudioTracks    []AudioTrack    `json:"audio_tracks"`
	SubtitleTracks []SubtitleTrack `json:"subtitle_tracks"`
}

// VideoStream is media.video. Every field can be null. Width and height
// are coded pixels. Checked against Iglo Video v1 at Iglo-OS 852b8d4
// on 2026-12-12.
type VideoStream struct {
	Codec          *string    `json:"codec"`
	Profile        *string    `json:"profile"`
	BitDepth       *int       `json:"bit_depth"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	HDRFormat      *string    `json:"hdr_format"`
	FrameRate      *FrameRate `json:"frame_rate"`
	ColorRange     *string    `json:"color_range"`
	ColorPrimaries *string    `json:"color_primaries"`
	ColorTransfer  *string    `json:"color_transfer"`
	ColorSpace     *string    `json:"color_space"`
	PixFmt         *string    `json:"pix_fmt"`
}

// FrameRate is a rational rate, like 24000/1001 for 23.976.
type FrameRate struct {
	Num int64 `json:"num"`
	Den int64 `json:"den"`
}

// PlaybackInfo is the response of POST /items/{id}/playback-info.
type PlaybackInfo struct {
	ItemID        string  `json:"item_id"`
	PlaySessionID *string `json:"play_session_id"`
	MediaRevision string  `json:"media_revision"`
	StreamURL     *string `json:"stream_url"`
	SourceStartMS *int64  `json:"source_start_ms"`
	SourceEndMS   *int64  `json:"source_end_ms"`
	Playable      struct {
		OK     bool    `json:"ok"`
		Reason *string `json:"reason"`
	} `json:"playable"`
	Media *Media `json:"media"`
}

// UnplayableError carries the typed reason of a negative verdict.
type UnplayableError struct{ Reason string }

func (e *UnplayableError) Unwrap() error { return video.ErrUnplayable }

var unplayableText = map[string]string{
	"unsupported_container":    "Iglo Video can't stream this file's container.",
	"unsupported_video_codec":  "Iglo Video can't stream this file's video codec.",
	"unsupported_on_device":    "This TV can't play this file directly.",
	"missing_video_track":      "This file has no video track.",
	"probe_failed":             "Iglo Video could not read this file.",
	"episode_boundary_unknown": "This episode shares a file with another one. Play the first episode of the file instead.",
}

func (e *UnplayableError) Error() string {
	if text, ok := unplayableText[e.Reason]; ok {
		return text
	}
	return "Iglo Video can't play this title (" + e.Reason + ")."
}

// PlaybackInfo prepares a play session. A negative verdict is an
// *UnplayableError.
func (c *Client) PlaybackInfo(ctx context.Context, id string) (PlaybackInfo, error) {
	var info PlaybackInfo
	if err := c.post(ctx, "/items/"+url.PathEscape(id)+"/playback-info", struct{}{}, &info); err != nil {
		return PlaybackInfo{}, err
	}
	if !info.Playable.OK {
		reason := "unknown"
		if info.Playable.Reason != nil {
			reason = *info.Playable.Reason
		}
		return info, &UnplayableError{Reason: reason}
	}
	if info.PlaySessionID == nil || *info.PlaySessionID == "" || info.StreamURL == nil {
		return PlaybackInfo{}, errors.New("Iglo Video did not provide a stream")
	}
	if _, err := c.MediaURL(*info.StreamURL); err != nil {
		return PlaybackInfo{}, err
	}
	return info, nil
}

// MediaURL turns a same-origin media path into the URL mpv opens. mpv
// cannot dial one address under another name, so it uses the service IP
// and verifies the IP SAN against the pinned root.
func (c *Client) MediaURL(path string) (string, error) {
	address, err := url.Parse(path)
	if err != nil || address.IsAbs() || address.Host != "" || address.User != nil || address.Fragment != "" ||
		!strings.HasPrefix(address.Path, apiBase+"/") || strings.Contains(address.Path, "..") {
		return "", errors.New("Iglo Video returned a media link that is not on the service")
	}
	result := *c.origin
	result.Path, result.RawPath, result.RawQuery = address.Path, address.RawPath, address.RawQuery
	return result.String(), nil
}

// CheckStream sends HEAD to a stream after the player failed to read it.
// The contract answers 409 session_closed or 410 media_changed when the
// session or its file is gone. Those match video.ErrSessionClosed.
func (c *Client) CheckStream(ctx context.Context, path string) error {
	if _, err := c.MediaURL(path); err != nil {
		return err
	}
	address := *c.base
	address.Path, address.RawQuery = path, ""
	if parsed, err := url.Parse(path); err == nil {
		address.Path, address.RawPath, address.RawQuery = parsed.Path, parsed.RawPath, parsed.RawQuery
	}
	response, err := c.send(ctx, http.MethodHead, address.String(), nil, false, nil)
	if err != nil {
		return err
	}
	response.Body.Close()
	return nil
}

// AuthHeader is the device header for mpv. It is never logged.
func (c *Client) AuthHeader() http.Header {
	return http.Header{"Authorization": {"Bearer " + c.currentToken()}}
}

// Event is one progress write. Its JSON is kept so a retry sends the
// same payload.
type Event struct {
	PlaySessionID string `json:"play_session_id"`
	EventID       string `json:"event_id"`
	Sequence      int    `json:"sequence"`
	Type          string `json:"type"`
	PositionMS    int64  `json:"position_ms"`
	Paused        bool   `json:"paused"`
	Outcome       string `json:"outcome,omitempty"`
}

type Ack struct {
	EventID      string  `json:"event_id"`
	Applied      bool    `json:"applied"`
	LastSequence int     `json:"last_sequence"`
	Viewer       *Viewer `json:"viewer"`
}

// Reporter sends the progress events of one play session in order.
// Unacknowledged events stay queued and go again, unchanged, before any
// newer event. After session_closed it drops its queue and returns an
// error that matches video.ErrSessionClosed. The screen then prepares a new
// session and a new Reporter.
type Reporter struct {
	client *Client
	item   string

	mu       sync.Mutex
	session  string
	sequence int
	queue    []queued
	closed   bool
}

type queued struct {
	event Event
	body  []byte
}

func newReporter(client *Client, item, session string) *Reporter {
	return &Reporter{client: client, item: item, session: session}
}

func eventID() string {
	var data [12]byte
	_, _ = rand.Read(data[:])
	return "ev_" + hex.EncodeToString(data[:])
}

// The manual watched route and idempotent event ID were checked against
// Iglo Video v1 in docs/video/api-v1.md on 2026-12-11.
func (c *Client) watchMarker(item string) func(context.Context) error {
	body := struct {
		EventID string `json:"event_id"`
	}{EventID: eventID()}
	route := "/items/" + url.PathEscape(item) + "/watched"
	return func(ctx context.Context) error {
		return c.post(ctx, route, body, nil)
	}
}

var errClosed = &Error{Status: 409, Code: "session_closed", Message: "This play session is closed."}

// Send queues one event and flushes the queue. An error leaves the
// unsent events queued for the next call.
func (r *Reporter) Send(ctx context.Context, kind string, position time.Duration, paused bool, outcome string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return errClosed
	}
	if kind != "" {
		r.enqueue(kind, position, paused, outcome)
	}
	err := r.flush(ctx)
	if errors.Is(err, video.ErrSessionClosed) {
		r.queue, r.closed = nil, true
	}
	return err
}

// Queue adds an event without sending it. The next Send or Flush sends it.
func (r *Reporter) Queue(kind string, position time.Duration, paused bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.enqueue(kind, position, paused, "")
}

// Flush sends the queued events again, unchanged and in order.
func (r *Reporter) Flush(ctx context.Context) error {
	return r.Send(ctx, "", 0, false, "")
}

func (r *Reporter) enqueue(kind string, position time.Duration, paused bool, outcome string) {
	r.sequence++
	event := Event{
		PlaySessionID: r.session, EventID: eventID(), Sequence: r.sequence, Type: kind,
		PositionMS: max(0, position.Milliseconds()), Paused: paused, Outcome: outcome,
	}
	body, _ := json.Marshal(event)
	r.queue = append(r.queue, queued{event, body})
	if len(r.queue) > maxQueued {
		// Keep the oldest event, which can be the start, and drop the next
		// one. Gaps in the sequence are allowed after start.
		r.queue = append(r.queue[:1], r.queue[2:]...)
	}
}

const maxQueued = 64

func (r *Reporter) flush(ctx context.Context) error {
	for len(r.queue) > 0 {
		next := r.queue[0]
		var ack Ack
		err := r.client.postRaw(ctx, "/items/"+url.PathEscape(r.item)+"/progress", next.body, &ack)
		if err != nil {
			var failure *Error
			if errors.As(err, &failure) && failure.Status >= 400 && failure.Status < 500 &&
				failure.Code != "rate_limited" && !failure.Is(video.ErrSessionClosed) {
				// The service refused this event for good. Retrying the
				// same payload cannot change that.
				r.queue = r.queue[1:]
				continue
			}
			return err
		}
		if ack.EventID != "" && ack.EventID != next.event.EventID {
			return fmt.Errorf("Iglo Video acknowledged a different event")
		}
		r.queue = r.queue[1:]
	}
	return nil
}

// Pending reports the events still waiting for an acknowledgement.
func (r *Reporter) Pending() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	events := make([]Event, len(r.queue))
	for i, entry := range r.queue {
		events[i] = entry.event
	}
	return events
}

func (c *Client) postRaw(ctx context.Context, path string, body []byte, result any) error {
	response, err := c.send(ctx, http.MethodPost, c.endpoint(path, nil), strings.NewReader(string(body)), true, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return errors.New("could not read the Iglo Video response")
	}
	return nil
}
