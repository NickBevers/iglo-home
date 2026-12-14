package mpv

import (
	"context"
	"encoding/json"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback"
	"github.com/NickBevers/iglo-home/internal/ui/playback/settings"
)

const timelineID = 1

type timelineOverlay struct {
	state         playback.Timeline
	drawn         playback.Timeline
	shown         bool
	position      float64
	duration      float64
	preview       bool
	target        float64
	settings      playbackSettings
	homeFocused   bool
	drawnHome     bool
	drawnSettings uint64
}

func (t *timelineOverlay) observe(name string, data json.RawMessage) {
	switch name {
	case "time-pos", "duration":
		var seconds *float64
		if json.Unmarshal(data, &seconds) != nil || seconds == nil || *seconds < 0 {
			return
		}
		if name == "time-pos" {
			t.position = *seconds
			t.state.Position = int(*seconds)
		} else {
			t.duration = *seconds
			t.state.Duration = int(*seconds)
		}
	case "track-list":
		t.settings.observe(data)
	case "pause":
		_ = json.Unmarshal(data, &t.state.Paused)
	}
}

func (t *timelineOverlay) showTransport(wasPaused bool) {
	t.state.Transport = playback.ShowPause
	if wasPaused {
		t.state.Transport = playback.ShowPlay
	}
}

func (t *timelineOverlay) clearTransport() {
	t.state.Transport = playback.NoTransport
}

// osd-overlay takes named parameters. ASS events and their fixed resolution
// were checked against mpv 0.40.0 input.rst on 2026-12-10.
func (s *session) drawTimeline(ctx context.Context) error {
	t := &s.timeline
	state := t.state
	if t.preview {
		state.Position = int(t.target)
	}
	state.SettingsOpen = t.settings.open
	if t.shown && state == t.drawn && (!t.settings.open || t.settings.revision == t.drawnSettings && t.homeFocused == t.drawnHome) {
		return nil
	}
	data := state.ASS()
	if t.settings.open {
		panel := t.settings.panel()
		panel.HomeFocused = t.homeFocused
		data = settings.Scrim() + data + panel.ASS()
	}
	err := s.callCommand(ctx, "osd-overlay", map[string]any{
		"name": "osd-overlay", "id": timelineID, "format": "ass-events",
		"data": data, "res_x": theme.Width, "res_y": theme.Height,
	})
	if err == nil {
		t.drawn, t.shown, t.drawnSettings, t.drawnHome = state, true, t.settings.revision, t.homeFocused
	}
	return err
}

func (s *session) hideTimeline(ctx context.Context) {
	if s.timeline.shown {
		err := s.callCommand(ctx, "osd-overlay", map[string]any{
			"name": "osd-overlay", "id": timelineID, "format": "none", "data": "",
		})
		if err == nil {
			s.timeline.shown = false
		}
	}
}
