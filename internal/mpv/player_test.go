package mpv

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
)

const testToken = "example-test-token"

type testDisplay struct {
	transitions []string
	restoreErr  error
}

func (d *testDisplay) Present(*image.RGBA, ...image.Rectangle) error { return nil }

func (d *testDisplay) Release() error {
	d.transitions = append(d.transitions, "release")
	return nil
}

func (d *testDisplay) Acquire() error {
	d.transitions = append(d.transitions, "acquire")
	return d.restoreErr
}

type loadingTestDisplay struct {
	testDisplay
	cleared bool
	tick    chan struct{}
}

func (d *loadingTestDisplay) ReleaseWithFrame(frame *image.RGBA) error {
	if frame == nil || !frame.Bounds().In(display.Bounds()) || frame.Bounds().Empty() {
		return errors.New("loading frame does not fit the screen")
	}
	d.transitions = append(d.transitions, "loading")
	return d.Release()
}

func (d *loadingTestDisplay) UpdateReleasedFrame(frame *image.RGBA) {
	if frame == nil {
		d.cleared = true
		return
	}
	select {
	case d.tick <- struct{}{}:
	default:
	}
}

func TestPlayClearsLoadingWhenPlaybackStarts(t *testing.T) {
	screen := &loadingTestDisplay{tick: make(chan struct{}, 1)}
	player := Player{Display: screen, Binary: fakeBinary(t, "loading")}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var started bool
	err := player.Play(ctx, Request{Source: "/film.mkv"}, nil, func(event Event) {
		switch event.Kind {
		case FileLoaded:
			// Loading still animates after file-loaded while the first frame
			// is pending.
			select {
			case <-screen.tick:
			case <-ctx.Done():
				t.Error("loading did not animate")
			}
		case PropertyChanged:
			started = screen.cleared
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !started || !slices.Equal(screen.transitions, []string{"loading", "release", "acquire"}) {
		t.Fatalf("loader cleared before return = %v, display calls %v", started, screen.transitions)
	}
}

func TestPlayCancelsFromLoadingButton(t *testing.T) {
	screen := &loadingTestDisplay{tick: make(chan struct{}, 1)}
	player := Player{Display: screen, Binary: fakeBinary(t, "cancel-loading")}
	actions := make(chan input.Action, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := player.Play(ctx, Request{Source: "/film.mkv"}, actions, func(event Event) {
		switch event.Kind {
		case FileLoaded:
			actions <- input.Action{Kind: input.OK}
		case PlaybackStarted:
			t.Error("playback started after cancelling the loader")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !screen.cleared || !slices.Equal(screen.transitions, []string{"loading", "release", "acquire"}) {
		t.Fatalf("loader cleared = %v, display calls %v", screen.cleared, screen.transitions)
	}
}

func TestHDRKeepsTheHDRRendererWhenSDROverlayIsEnabled(t *testing.T) {
	player := Player{DRM: true, SDRVideoOverlay: true, HDRRenderSize: "1280x720"}
	hdr := player.arguments("ipc", Request{HDR: true})
	for _, want := range []string{"--vo=gpu-next", "--target-colorspace-hint=yes", "--drm-format=xrgb2101010", "--drm-draw-surface-size=1280x720"} {
		if !slices.Contains(hdr, want) {
			t.Errorf("HDR playback is missing %s", want)
		}
	}
	if slices.Contains(hdr, "--gpu-hwdec-interop=drmprime-overlay") {
		t.Error("HDR used the SDR overlay")
	}
	sdr := player.arguments("ipc", Request{})
	if !slices.Contains(sdr, "--gpu-hwdec-interop=drmprime-overlay") || slices.Contains(sdr, "--drm-draw-surface-size=1280x720") {
		t.Errorf("unexpected SDR arguments: %v", sdr)
	}
}

type hdrTestDisplay struct {
	loadingTestDisplay
}

func (d *hdrTestDisplay) ReleaseHDRFrame(frame *image.RGBA, _ display.HDRSignal) error {
	d.transitions = append(d.transitions, "hdr")
	return d.ReleaseWithFrame(frame)
}

func TestHDR10ScanoutFallsBackBeforeReportingPlayback(t *testing.T) {
	screen := &hdrTestDisplay{}
	player := Player{Display: screen, DRM: true, Binary: fakeBinary(t, "hdr-software")}
	request := Request{Source: "/film.mkv", HDR: true, HDR10Scanout: true}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	starts := 0
	err := player.Play(ctx, request, nil, func(event Event) {
		if event.Kind == PlaybackStarted {
			starts++
		}
	})
	if err != nil || starts != 1 || !slices.Equal(screen.transitions,
		[]string{"hdr", "loading", "release", "acquire", "loading", "release", "acquire"}) {
		t.Fatalf("playback starts = %d, display calls %v, error %v", starts, screen.transitions, err)
	}
}

func TestPlayObservesAndHandlesInput(t *testing.T) {
	screen := &testDisplay{}
	player := Player{Display: screen, Binary: fakeBinary(t, "control")}
	actions := make(chan input.Action, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	t.Cleanup(cancel)
	var events []Event
	request := Request{
		Source:        "https://example.test/movies/1",
		Start:         3*time.Second + 500*time.Millisecond,
		Headers:       http.Header{"Authorization": {"MediaBrowser Token=\"" + testToken + "\"", "Another value, with commas"}},
		AudioLanguage: "jpn",
	}
	if err := player.Play(ctx, request, actions, func(event Event) {
		events = append(events, event)
		if event.Kind == FileLoaded {
			for _, kind := range []input.Kind{input.PlayPause, input.Previous, input.Home} {
				actions <- input.Action{Kind: kind}
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(screen.transitions, []string{"release", "acquire"}) {
		t.Fatalf("display calls %v", screen.transitions)
	}
	want := []Event{
		{Kind: FileLoaded},
		{Kind: PropertyChanged, Property: "track-list", Data: json.RawMessage(`[{"id":1,"type":"audio"}]`)},
		{Kind: PropertyChanged, Property: "pause", Data: json.RawMessage("true")},
		{Kind: PropertyChanged, Property: "duration", Data: json.RawMessage("90")},
		{Kind: PropertyChanged, Property: "time-pos", Data: json.RawMessage("13.5")},
		{Kind: ReturningHome},
		{Kind: EndFile, Reason: "stop"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("got events %v, want %v", events, want)
	}
}

func TestPlayRestoresDisplay(t *testing.T) {
	restoreFailure := errors.New("acquire failed")
	for _, tc := range []struct {
		name      string
		mode      string
		wantError string
		cancel    bool
		restore   error
	}{
		{name: "natural end", mode: "eof"},
		{name: "native window close", mode: "close"},
		{name: "load error", mode: "load-error", wantError: "mpv could not play the media"},
		{name: "process startup error", mode: "startup-error", wantError: "mpv exited before opening its socket"},
		{name: "cancelled playback", mode: "cancel", cancel: true, wantError: "context canceled"},
		{name: "restore error", mode: "eof", restore: restoreFailure, wantError: "could not restore the display"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := &testDisplay{restoreErr: tc.restore}
			player := Player{Display: screen, Binary: fakeBinary(t, tc.mode)}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			t.Cleanup(cancel)
			err := player.Play(ctx, Request{Source: "/film.mkv"}, nil, func(event Event) {
				if tc.cancel && event.Kind == FileLoaded {
					cancel()
				}
			})
			if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("got %v, expected %q", err, tc.wantError)
			}
			if tc.restore != nil && (!errors.Is(err, display.ErrRestore) || !errors.Is(err, tc.restore)) {
				t.Fatalf("restore errors unavailable in %v", err)
			}
			if !slices.Equal(screen.transitions, []string{"release", "acquire"}) {
				t.Fatalf("display calls %v", screen.transitions)
			}
		})
	}
}

func TestPlayRejectsHeaderInjection(t *testing.T) {
	screen := &testDisplay{}
	player := Player{Display: screen}
	req := Request{Source: "example.mkv", Headers: http.Header{"Authorization": {"x\r\nOther: y"}}}
	if err := player.Play(context.Background(), req, nil, nil); err == nil || err.Error() != "invalid playback header value" {
		t.Fatalf("unexpected error %v", err)
	}
	if len(screen.transitions) != 0 {
		t.Fatalf("changed display before validating the request: %v", screen.transitions)
	}
}

func TestTimelineClearSuppliesEmptyData(t *testing.T) {
	client, server := net.Pipe()
	session := newSession(client, nil)
	defer session.close()
	defer server.Close()
	got := make(chan map[string]any, 1)
	go func() {
		var wire struct {
			Arguments map[string]any `json:"command"`
			RequestID int64          `json:"request_id"`
		}
		if err := json.NewDecoder(server).Decode(&wire); err != nil {
			got <- nil
			return
		}
		got <- wire.Arguments
		_ = json.NewEncoder(server).Encode(message{RequestID: wire.RequestID, Error: "success"})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	session.timeline.shown = true
	session.hideTimeline(ctx)
	select {
	case command := <-got:
		if data, present := command["data"]; command["format"] != "none" || !present || data != "" {
			t.Fatalf("unexpected clear command %v", command)
		}
	case <-ctx.Done():
		t.Fatal("no timeline clear command")
	}
	if session.timeline.shown {
		t.Fatal("the timeline is still marked visible")
	}
}

func fakeBinary(t *testing.T, mode string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("IGLO_MPV_TEST_EXE", exe)
	t.Setenv("IGLO_MPV_TEST_MODE", mode)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	path := filepath.Join(t.TempDir(), "mpv")
	wrapper := "#!/bin/sh\nexec \"$IGLO_MPV_TEST_EXE\" -test.run=^TestMPVProcessHelper$ -- \"$@\"\n"
	if err := os.WriteFile(path, []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// This test also serves as the fake mpv executable started by Player.
func TestMPVProcessHelper(t *testing.T) {
	mode := os.Getenv("IGLO_MPV_TEST_MODE")
	if mode == "" {
		return
	}
	if mode == "startup-error" {
		os.Exit(3)
	}
	var socket string
	for _, arg := range os.Args {
		if strings.Contains(arg, testToken) || strings.Contains(arg, "example.test") {
			t.Fatal("media credentials were present in argv")
		}
		if path, ok := strings.CutPrefix(arg, "--input-ipc-server="); ok {
			socket = path
		}
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	send := func(m message) {
		t.Helper()
		if err := enc.Encode(m); err != nil {
			t.Fatal(err)
		}
	}
	var watched []string
	var nextID int64
	headerReceived := false
	progressSeen := false
	for {
		var wire struct {
			Arguments json.RawMessage `json:"command"`
			RequestID int64           `json:"request_id"`
		}
		if err := dec.Decode(&wire); err != nil {
			t.Fatal(err)
		}
		nextID++
		if wire.RequestID != nextID || len(wire.Arguments) == 0 {
			t.Fatalf("out of order or empty command: %s", wire.Arguments)
		}
		if wire.Arguments[0] == '{' {
			var overlay struct {
				Name   string `json:"name"`
				Format string `json:"format"`
				ASS    string `json:"data"`
				Width  int    `json:"res_x"`
				Height int    `json:"res_y"`
			}
			if err := json.Unmarshal(wire.Arguments, &overlay); err != nil {
				t.Fatal(err)
			}
			if overlay.Name == "osd-overlay" && overlay.Format == "none" && overlay.ASS == "" {
				send(message{RequestID: wire.RequestID, Error: "success"})
				continue
			}
			if overlay.Name != "osd-overlay" || overlay.Format != "ass-events" || overlay.Width != 1920 ||
				overlay.Height != 1080 || !strings.Contains(overlay.ASS, `\pos(0,972)`) {
				t.Fatalf("unexpected timeline command %s", wire.Arguments)
			}
			send(message{RequestID: wire.RequestID, Error: "success"})
			if !progressSeen {
				progressSeen = true
				send(message{Event: PropertyChanged, Name: "duration", Data: json.RawMessage("90")})
			}
			continue
		}
		req := command{RequestID: wire.RequestID}
		if err := json.Unmarshal(wire.Arguments, &req.Arguments); err != nil || len(req.Arguments) == 0 {
			t.Fatalf("invalid command: %s", wire.Arguments)
		}
		var sendAfterReply []message
		switch req.Arguments[0] {
		case "set_property":
			want := []any{"set_property", "options/http-header-fields",
				[]any{"Authorization: MediaBrowser Token=\"" + testToken + "\"", "Authorization: Another value, with commas"}}
			if !reflect.DeepEqual(req.Arguments, want) {
				t.Fatalf("unexpected header command %v", req.Arguments)
			}
			headerReceived = true
		case "observe_property":
			watched = append(watched, req.Arguments[2].(string))
		case "loadfile":
			if !slices.Equal(watched, []string{"time-pos", "pause", "duration", "track-list"}) {
				t.Fatalf("unexpected observed properties %v", watched)
			}
			if mode == "control" {
				options := map[string]any{"start": "3.5", "alang": "jpn"}
				if !headerReceived || !reflect.DeepEqual(req.Arguments[1:], []any{"https://example.test/movies/1", "replace", float64(-1), options}) {
					t.Fatalf("unexpected load options %v", req.Arguments)
				}
			}
			if mode == "load-error" {
				sendAfterReply = append(sendAfterReply, message{Event: EndFile, Reason: "error"})
				break
			}
			sendAfterReply = append(sendAfterReply, message{Event: FileLoaded})
			if mode == "eof" {
				sendAfterReply = append(sendAfterReply, message{Event: EndFile, Reason: "eof"})
			}
			if mode == "hdr-software" {
				sendAfterReply = append(sendAfterReply, message{Event: PlaybackStarted})
				if !strings.HasSuffix(socket, "-hdr") {
					sendAfterReply = append(sendAfterReply, message{Event: EndFile, Reason: "eof"})
				}
			}
			if mode == "loading" {
				sendAfterReply = append(sendAfterReply, message{Event: PlaybackStarted},
					message{Event: PropertyChanged, Name: "time-pos", Data: json.RawMessage("1")},
					message{Event: EndFile, Reason: "eof"})
			}
			if mode == "control" {
				sendAfterReply = append(sendAfterReply, message{Event: PropertyChanged, Name: "track-list", Data: json.RawMessage(`[{"id":1,"type":"audio"}]`)})
			}
		case "get_property":
			if mode != "hdr-software" || !reflect.DeepEqual(req.Arguments[1:], []any{"hwdec-current"}) {
				t.Fatalf("unexpected property query %v", req.Arguments)
			}
			send(message{RequestID: req.RequestID, Error: "success", Data: json.RawMessage(`"no"`)})
			continue
		case "cycle":
			if !reflect.DeepEqual(req.Arguments[1:], []any{"pause"}) {
				t.Fatalf("unexpected pause command %v", req.Arguments)
			}
			// A pending event can arrive before the reply.
			send(message{Event: PropertyChanged, Name: "pause", Data: json.RawMessage("true")})
		case "no-osd":
			if !progressSeen || !reflect.DeepEqual(req.Arguments[1:], []any{"seek", float64(-60), "relative+exact"}) {
				t.Fatalf("unexpected seek command %v", req.Arguments)
			}
			sendAfterReply = append(sendAfterReply, message{Event: PropertyChanged, Name: "time-pos", Data: json.RawMessage("13.5")})
		case "stop":
			sendAfterReply = append(sendAfterReply, message{Event: EndFile, Reason: "stop"})
		case "quit":
			return
		default:
			t.Fatalf("unexpected command %v", req.Arguments)
		}
		send(message{RequestID: req.RequestID, Error: "success"})
		for _, m := range sendAfterReply {
			send(m)
		}
		if mode == "close" && req.Arguments[0] == "loadfile" {
			return
		}
	}
}

type cadenceDisplay struct{ testDisplay }

func (d *cadenceDisplay) PlaybackMode(float64) (string, string, string) {
	return "3840x2160@25.00", "/dev/dri/card1", "HDMI-A-1"
}

func TestPlaybackModeKeepsExplicitOverride(t *testing.T) {
	player := Player{DRM: true, Display: &cadenceDisplay{}}
	request := Request{HDR: true, FrameRate: 25}
	if args := player.arguments("ipc", request); !slices.Contains(args, "--drm-mode=3840x2160@25.00") || !slices.Contains(args, "--drm-device=/dev/dri/card1") || !slices.Contains(args, "--drm-connector=HDMI-A-1") {
		t.Errorf("HDR playback missed supported source cadence: %v", args)
	}
	player.DRMMode = "3840x2160@60"
	if args := player.arguments("ipc", request); !slices.Contains(args, "--drm-mode=3840x2160@60") {
		t.Errorf("explicit mode was ignored: %v", args)
	}
	player.DRMMode = ""
	request.HDR = false
	if args := player.arguments("ipc", request); slices.Contains(args, "--drm-mode=3840x2160@25.00") {
		t.Errorf("SDR unexpectedly used the HDR mode: %v", args)
	}
}

func TestAudioStreamSilenceIsOptIn(t *testing.T) {
	const option = "--audio-stream-silence=yes"
	player := Player{DRM: true}
	if slices.Contains(player.argumentsFor("ipc", Request{}, false), option) {
		t.Fatal("audio stream silence must default to off")
	}
	player.AudioStreamSilence = true
	for _, scanout := range []bool{false, true} {
		if !slices.Contains(player.argumentsFor("ipc", Request{}, scanout), option) {
			t.Errorf("missing audio keepalive with scanout=%v", scanout)
		}
	}
}
