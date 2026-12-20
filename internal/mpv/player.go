// Package mpv runs a single playback session and drives it over JSON IPC.
package mpv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/playback/loading"
)

type Request struct {
	HDR               bool
	HDR10Scanout      bool
	HLGScanout        bool
	FrameRate         float64
	Source            string
	Start             time.Duration
	Headers           http.Header
	AudioLanguage     string
	SubtitleLanguage  string
	SubtitlesDisabled bool
	Loading           loading.Details
	// End stops playback at this time in the file. Zero plays to the end.
	End time.Duration
	// From is the earliest time in the file a seek may reach. With From or
	// End set, seeks stay inside that interval, and stop short of End so
	// a seek is never taken for the natural end.
	From time.Duration
	// TLSCAFile replaces the system roots for this source and its
	// subtitles. Verification stays on either way.
	TLSCAFile string
	// NoRedirects asks FFmpeg not to follow HTTP redirects, so the device
	// header never leaves the service. See argumentsFor for what that covers.
	NoRedirects bool
	// Tracks picks tracks once the file has loaded. Nil keeps the
	// language options above.
	Tracks *Tracks
}

// Tracks chooses tracks by their order among the embedded tracks of one
// type, and adds external subtitles after the file loads.
type Tracks struct {
	AudioOrder        *int
	SubtitleOrder     *int
	ExternalSubtitles []string
	// SelectSubtitle is one of ExternalSubtitles, or empty.
	SelectSubtitle string
}

type EventKind string

const (
	FileLoaded      EventKind = "file-loaded"
	PlaybackStarted EventKind = "playback-restart"
	EndFile         EventKind = "end-file"
	PropertyChanged EventKind = "property-change"
	ReturningHome   EventKind = "returning-home"
	// Seek is the mpv 0.40.0 event name, checked in DOCS/man/input.rst on
	// 2026-12-11.
	Seek EventKind = "seek"
	// SeekLanded is a playback-restart after the first one. mpv sends
	// that event when a seek lands, and Play reports the first one as
	// PlaybackStarted.
	SeekLanded EventKind = "seek-landed"
)

type Event struct {
	Kind     EventKind
	Property string
	Data     json.RawMessage
	Reason   string
}

// Player runs at most one session at a time. Binary defaults to mpv.
type Player struct {
	Display             display.Display
	Binary              string
	DRM                 bool
	SDRVideoOverlay     bool
	DisableHDR10Scanout bool
	HDRRenderSize       string
	DRMDevice           string
	DRMConnector        string
	DRMMode             string
	DRMFormat           string
	HWDec               string
	AudioDevice         string
	AudioSPDIF          string
	AudioStreamSilence  bool

	mu sync.Mutex
}

// Play gives the screen to mpv and reacquires it after the process has exited.
// notify runs in the playback loop and may be nil. It should return promptly.
func (p *Player) Play(ctx context.Context, request Request, actions <-chan input.Action, notify func(Event)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if request.Source == "" || request.Start < 0 || request.End < 0 || request.From < 0 ||
		(request.End > 0 && (request.End <= request.Start || request.End <= request.From)) {
		return errors.New("invalid playback source or start time")
	}
	if p.Display == nil {
		return errors.New("playback requires a display")
	}
	headers, err := headerFields(request.Headers)
	if err != nil {
		return err
	}
	if !p.mu.TryLock() {
		return errors.New("mpv is already playing")
	}
	defer p.mu.Unlock()

	dir, err := os.MkdirTemp("", "iglo-mpv-")
	if err != nil {
		return fmt.Errorf("could not create the mpv socket directory: %w", err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "ipc")
	if signal := p.scanoutSignal(request); signal != display.SDR {
		started, err := p.playAttempt(ctx, request, actions, notify, headers, socket+"-hdr", signal)
		if err == nil || started || ctx.Err() != nil || errors.Is(err, display.ErrRestore) {
			return err
		}
		log.Print("HDR scanout unavailable. Retrying with the GPU renderer.")
	}
	_, err = p.playAttempt(ctx, request, actions, notify, headers, socket, display.SDR)
	return err
}

func (p *Player) scanoutSignal(request Request) display.HDRSignal {
	_, canSignalHDR := p.Display.(display.HDRDisplay)
	if !request.HDR || !p.DRM || !canSignalHDR || p.DisableHDR10Scanout ||
		(p.HWDec != "" && p.HWDec != "drm") || (p.DRMFormat != "" && p.DRMFormat != "xrgb8888") {
		return display.SDR
	}
	if request.HLGScanout {
		return display.HLG
	}
	if request.HDR10Scanout {
		return display.PQ
	}
	return display.SDR
}

func (p *Player) playAttempt(ctx context.Context, request Request, actions <-chan input.Action, notify func(Event),
	headers []string, socket string, signal display.HDRSignal) (bool, error) {
	scanout := signal != display.SDR
	args := p.argumentsFor(socket, request, scanout)
	started := false
	err := p.withLoadingDisplay(request.Loading, signal, func(ready func()) error {
		proc, err := startProcess(p.Binary, args)
		if err != nil {
			return err
		}
		defer proc.stop()
		conn, err := proc.connect(ctx, socket)
		if err != nil {
			return err
		}
		session := newSession(conn, func(event Event) {
			if event.Kind == PlaybackStarted {
				started = true
				if ready != nil {
					ready()
				}
			}
			if notify != nil {
				notify(event)
			}
		})
		defer session.close()
		session.cancelOnOK = ready != nil
		if screen, ok := p.Display.(idleSettings); ok {
			session.idle.level, session.idle.deep = screen.OLEDSettings()
		}
		if scanout {
			session.validateStart = func(ctx context.Context) error {
				if err := session.validateHDRDecoder(ctx, signal); err != nil {
					return err
				}
				if ready != nil {
					ready()
				}
				return session.call(ctx, "set_property", "pause", false)
			}
		}

		if err := session.prepare(ctx, request, headers); err != nil {
			return err
		}
		err = session.play(ctx, actions)
		if errors.Is(err, errConnectionClosed) && proc.wait(100*time.Millisecond) && proc.err == nil && session.loaded && (!scanout || started) {
			return nil
		}
		return err
	})
	return started, err
}

// Options and DRM output checked against mpv 0.40.0 on 2026-12-10.
// Raspberry Pi OS Trixie ships 0.40.0-3+deb13u1.
func (p *Player) arguments(socket string, request Request) []string {
	return p.argumentsFor(socket, request, false)
}

func (p *Player) argumentsFor(socket string, request Request, scanout bool) []string {
	hwdec := p.HWDec
	if hwdec == "" {
		hwdec = "auto-safe"
		if p.DRM {
			hwdec = "drm"
		}
	}
	args := []string{
		"--no-config",
		"--no-terminal",
		"--idle=yes",
		"--fullscreen",
		"--load-scripts=no",
		"--ytdl=no",
		"--sub-auto=no",
		"--tls-verify=yes",
		"--osd-duration=3000",
		"--osd-align-x=center",
		"--osd-align-y=bottom",
		"--osd-margin-y=125",
		"--osd-bar-align-y=0.73",
		"--osd-bar-h=1.1",
		"--osd-bar-marker-style=line",
		"--hwdec=" + hwdec,
		"--input-ipc-server=" + socket,
	}
	format := p.DRMFormat
	if p.DRM {
		args = append(args, "--gpu-context=drm", "--hwdec-codecs=all")
		if scanout || (p.SDRVideoOverlay && !request.HDR) {
			// mpv 0.40 on Pi 4 can scan out DRM PRIME video directly.
			surface := "1920x1080"
			if scanout {
				surface, format = "1280x720", "xrgb8888"
				args = append(args, "--pause=yes")
			}
			args = append(args, "--vo=gpu", "--gpu-api=opengl", "--profile=fast",
				"--gpu-hwdec-interop=drmprime-overlay", "--drm-draw-plane=overlay",
				"--drm-drmprime-video-plane=primary", "--drm-draw-surface-size="+surface)
		} else {
			args = append(args, "--vo=gpu-next", "--target-colorspace-hint=yes")
			if request.HDR && p.HDRRenderSize != "" {
				args = append(args, "--drm-draw-surface-size="+p.HDRRenderSize,
					"--gpu-api=opengl", "--profile=fast", "--hdr-compute-peak=no",
					"--scale=bilinear", "--cscale=bilinear", "--dscale=bilinear",
					"--deband=no", "--sigmoid-upscaling=no")
				if format == "" {
					format = "xrgb2101010"
				}
			}
		}
	}
	mode, device, connector := p.DRMMode, p.DRMDevice, p.DRMConnector
	if p.DRM && mode == "" && request.HDR && request.FrameRate > 0 {
		if output, ok := p.Display.(interface {
			PlaybackMode(float64) (string, string, string)
		}); ok {
			var matchedDevice, matchedConnector string
			mode, matchedDevice, matchedConnector = output.PlaybackMode(request.FrameRate)
			if mode != "" {
				device, connector = matchedDevice, matchedConnector
			}
		}
	}
	if device != "" {
		args = append(args, "--drm-device="+device)
	}
	if connector != "" {
		args = append(args, "--drm-connector="+connector)
	}
	if mode != "" {
		args = append(args, "--drm-mode="+mode)
	}
	if format != "" {
		args = append(args, "--drm-format="+format)
	}
	if p.AudioDevice != "" {
		args = append(args, "--audio-device="+p.AudioDevice)
	}
	if p.AudioSPDIF != "" {
		args = append(args, "--audio-spdif="+p.AudioSPDIF)
	}
	if p.AudioStreamSilence {
		// mpv 0.40.0 options.rst documents keeping HDMI audio active
		// during seeks and pauses. Checked on 2026-12-20.
		args = append(args, "--audio-stream-silence=yes")
	}
	if request.TLSCAFile != "" {
		// mpv 0.40.0 DOCS/man/options.rst, checked on 2026-12-11.
		// --tls-verify=yes is always set above.
		args = append(args, "--tls-ca-file="+request.TLSCAFile)
	}
	if request.NoRedirects {
		// The Pi's FFmpeg 7.1.5-0+deb13u1+rpt2 backport honors this
		// option, verified with mpv 0.40.0 on 2026-12-12. Older FFmpeg
		// builds may ignore the option. Iglo Video serves streams directly.
		// See docs/pi-test.md for the Pi verification.
		args = append(args, "--stream-lavf-o=max_redirects=0")
	}
	return args
}

func (r Request) options() map[string]string {
	options := make(map[string]string)
	if r.Start > 0 {
		options["start"] = strconv.FormatFloat(r.Start.Seconds(), 'f', -1, 64)
	}
	if r.AudioLanguage != "" {
		options["alang"] = r.AudioLanguage
	}
	if r.SubtitleLanguage != "" {
		options["slang"] = r.SubtitleLanguage
	}
	if r.SubtitlesDisabled {
		options["sid"] = "no"
	}
	if r.End > 0 {
		options["end"] = strconv.FormatFloat(r.End.Seconds(), 'f', -1, 64)
	}
	return options
}

func headerFields(headers http.Header) ([]string, error) {
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var fields []string
	for _, key := range keys {
		if !validHeaderName(key) {
			return nil, errors.New("invalid playback header name")
		}
		for _, value := range headers[key] {
			for i := range len(value) {
				if value[i] < ' ' && value[i] != '\t' || value[i] == 127 {
					return nil, errors.New("invalid playback header value")
				}
			}
			fields = append(fields, key+": "+value)
		}
	}
	return fields, nil
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c))) {
			return false
		}
	}
	return true
}
