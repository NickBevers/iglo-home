package mpv

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// MusicBackdropState carries the music state and current transport overlay.
type MusicBackdropState struct {
	Playing bool
	Overlay string
}

// MusicBackdrop plays a local clip silently while the music service owns audio.
// An empty overlay clears the transport without interrupting the loop.
func (p *Player) MusicBackdrop(ctx context.Context, source string, frame *image.RGBA, updates <-chan MusicBackdropState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !p.DRM || p.Display == nil || !filepath.IsAbs(source) {
		return errors.New("music backdrop requires a local file and TV display")
	}
	if info, err := os.Stat(source); err != nil || !info.Mode().IsRegular() {
		return errors.New("music backdrop file is unavailable")
	}
	if !p.mu.TryLock() {
		return errors.New("mpv is already playing")
	}
	defer p.mu.Unlock()

	dir, err := os.MkdirTemp("", "iglo-music-backdrop-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "ipc")
	output, park := p.Display.(display.LoadingDisplay)
	run := func() error {
		proc, err := startProcess(p.Binary, p.musicBackdropArguments(socket))
		if err != nil {
			return err
		}
		defer proc.stop()
		conn, err := proc.connect(ctx, socket)
		if err != nil {
			return err
		}
		s := newSession(conn, func(event Event) {
			if event.Kind == PlaybackStarted && park {
				output.UpdateReleasedFrame(nil)
			}
		})
		defer s.close()
		if screen, ok := p.Display.(idleSettings); ok {
			s.idle.level, s.idle.deep = screen.OLEDSettings()
		}
		if err := s.call(ctx, "loadfile", source, "replace"); err != nil {
			return err
		}
		return s.playMusicBackdrop(ctx, updates)
	}
	if park {
		return display.WithLoadingFrame(output, frame, display.SDR, run)
	}
	return display.WithRelease(p.Display, run)
}

func (p *Player) musicBackdropArguments(socket string) []string {
	// mpv 0.40.0 options.rst documents file looping and audio selection.
	// Checked on 2026-12-20.
	return append(p.argumentsFor(socket, Request{}, false),
		"--loop-file=inf", "--aid=no", "--sid=no", "--osc=no", "--osd-level=0")
}

func (s *session) playMusicBackdrop(ctx context.Context, updates <-chan MusicBackdropState) error {
	load := time.NewTimer(loadTimeout)
	defer load.Stop()
	loadAt := load.C
	playing := true
	var shown string
	defer s.clearIdle(ctx)
	for !s.ended {
		if s.started && loadAt != nil {
			load.Stop()
			loadAt = nil
		}
		s.syncIdleWhen(ctx, s.started && !playing)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-loadAt:
			return errors.New("timed out waiting for the music backdrop")
		case <-s.idle.tick:
			s.drawIdle(ctx)
		case m, ok := <-s.messages:
			if !ok {
				return errConnectionClosed
			}
			s.dispatch(m)
		case update, ok := <-updates:
			if !ok {
				return nil
			}
			if update.Playing || update.Overlay != "" {
				s.clearIdle(ctx)
			}
			if playing != update.Playing {
				if err := s.call(ctx, "set_property", "pause", !update.Playing); err != nil {
					return err
				}
				playing = update.Playing
			}
			if update.Overlay == shown {
				continue
			}
			format := "none"
			if update.Overlay != "" {
				format = "ass-events"
			}
			err := s.callCommand(ctx, "osd-overlay", map[string]any{
				"name": "osd-overlay", "id": timelineID, "format": format,
				"data": update.Overlay, "res_x": theme.Width, "res_y": theme.Height,
			})
			if err != nil {
				return err
			}
			shown = update.Overlay
		}
	}
	if s.endReason == "error" {
		return errors.New("mpv could not play the music backdrop")
	}
	return nil
}
