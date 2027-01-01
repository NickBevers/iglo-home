package mpv

import (
	"context"
	"time"

	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/idle"
)

type idleSettings interface {
	OLEDSettings() (oledcare.Level, bool)
}

type pausedIdle struct {
	level      oledcare.Level
	deep       bool
	since      time.Time
	timer      *time.Timer
	tick       <-chan time.Time
	visible    bool
	suppressed input.Kind
}

func (i *pausedIdle) schedule(delay time.Duration) {
	if i.timer == nil {
		i.timer = time.NewTimer(delay)
	} else {
		i.timer.Reset(delay)
	}
	i.tick = i.timer.C
}

// Playback startup can briefly use pause to validate the HDR decoder.
// Start counting only once the player has begun showing the film.
func (s *session) syncIdle(ctx context.Context) {
	s.syncIdleWhen(ctx, s.started && s.timeline.state.Paused)
}

func (s *session) syncIdleWhen(ctx context.Context, eligible bool) {
	i := &s.idle
	if !eligible {
		if !i.since.IsZero() {
			s.clearIdle(ctx)
		}
		return
	}
	if i.since.IsZero() && (i.level != oledcare.Off || i.deep) {
		i.since = time.Now()
		if i.level != oledcare.Off {
			i.schedule(theme.OLEDIdleDelay)
		} else {
			i.schedule(theme.OLEDDeepDelay)
		}
	}
}

// mpv 0.40.0 DOCS/man/input.rst, checked on 2026-12-14. A separate
// osd-overlay above the timeline also covers built in subtitles.
const idleID = 2

func (s *session) drawIdle(ctx context.Context) {
	i := &s.idle
	i.tick = nil
	elapsed := time.Since(i.since)
	var data string
	if i.deep && elapsed >= theme.OLEDDeepDelay {
		position := int((elapsed - theme.OLEDDeepDelay) / theme.OLEDMoveInterval)
		data = idle.Deep(position)
	} else {
		data = idle.Dim(i.level.Brightness())
	}
	err := s.idleOverlay(ctx, map[string]any{
		"name": "osd-overlay", "id": idleID, "format": "ass-events", "z": 1,
		"data": data, "res_x": theme.Width, "res_y": theme.Height,
	})
	if err != nil {
		// A missing reply can still mean mpv applied the overlay. Clear
		// it once and skip protection until the next input or pause.
		s.removeIdle(ctx)
		return
	}
	i.visible = true
	if i.deep {
		if elapsed < theme.OLEDDeepDelay {
			i.schedule(time.Until(i.since.Add(theme.OLEDDeepDelay)))
		} else {
			i.schedule(theme.OLEDMoveInterval)
		}
	}
}

// OLED care is optional. Do not make a remote press wait for the full
// player timeout if mpv is slow to refresh its OSD.
func (s *session) idleOverlay(ctx context.Context, args map[string]any) error {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return s.callCommand(ctx, "osd-overlay", args)
}

func (s *session) removeIdle(ctx context.Context) {
	err := s.idleOverlay(ctx, map[string]any{
		"name": "osd-overlay", "id": idleID, "format": "none", "data": "",
	})
	if err != nil && ctx.Err() == nil {
		// Replace a stuck overlay with an empty one before resuming.
		_ = s.idleOverlay(ctx, map[string]any{
			"name": "osd-overlay", "id": idleID, "format": "ass-events", "data": "",
		})
	}
	s.idle.visible = false
}

func (s *session) clearIdle(ctx context.Context) {
	i := &s.idle
	if i.tick != nil {
		i.timer.Stop()
		i.tick = nil
	}
	i.since = time.Time{}
	if i.visible {
		s.removeIdle(ctx)
	}
}

// The center button resumes a film. In settings it could change tracks,
// so let the first press wake the dialog without changing its selection.
func (s *session) wakeIdle(ctx context.Context, action input.Action) bool {
	if action.Kind == input.HomeHeld {
		return true // only a game waits for it
	}
	i := &s.idle
	if action.Repeat && action.Kind == i.suppressed {
		return true
	}
	i.suppressed = ""
	woke := i.visible
	s.clearIdle(ctx)
	if !woke {
		return false
	}
	i.suppressed = action.Kind
	switch action.Kind {
	case input.OK:
		return s.timeline.settings.open || action.Repeat || !s.timeline.state.Paused
	case input.PlayPause, input.Home, input.Stop:
		return false
	}
	return true
}
