package mpv

import (
	"context"
	"encoding/json"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback"
)

const timelineID = 1

type timelineOverlay struct {
	state playback.Timeline
	drawn playback.Timeline
	shown bool
}

func (t *timelineOverlay) observe(name string, data json.RawMessage) {
	switch name {
	case "time-pos", "duration":
		var seconds *float64
		if json.Unmarshal(data, &seconds) != nil || seconds == nil || *seconds < 0 {
			return
		}
		if name == "time-pos" {
			t.state.Position = int(*seconds)
		} else {
			t.state.Duration = int(*seconds)
		}
	case "pause":
		_ = json.Unmarshal(data, &t.state.Paused)
	}
}

// osd-overlay takes named parameters. ASS events and their fixed resolution
// were checked against mpv 0.40.0 input.rst on 2026-12-10.
func (s *session) drawTimeline(ctx context.Context) error {
	t := &s.timeline
	if t.shown && t.state == t.drawn {
		return nil
	}
	state := t.state
	err := s.callCommand(ctx, "osd-overlay", map[string]any{
		"name": "osd-overlay", "id": timelineID, "format": "ass-events",
		"data": state.ASS(), "res_x": theme.Width, "res_y": theme.Height,
	})
	if err == nil {
		t.drawn, t.shown = state, true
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
