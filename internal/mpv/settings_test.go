package mpv

import (
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
)

func TestPlaybackTrackDialogRevealsOnlyAtEdges(t *testing.T) {
	s := session{}
	m := &s.timeline.settings
	for i := 1; i < 7; i++ {
		m.list = append(m.list, mpvTrack{ID: i, Type: "sub"})
	}
	m.begin()
	for _, step := range []struct {
		key   input.Kind
		focus int
		rows  string
	}{
		{input.Down, 1, "1–4 of 7 tracks"},
		{input.Down, 2, "1–4 of 7 tracks"},
		{input.Down, 3, "1–4 of 7 tracks"},
		{input.Down, 4, "2–5 of 7 tracks"},
		{input.Up, 3, "2–5 of 7 tracks"},
		{input.Up, 2, "2–5 of 7 tracks"},
		{input.Up, 1, "2–5 of 7 tracks"},
		{input.Up, 0, "1–4 of 7 tracks"},
	} {
		if err := s.changePlaybackSettings(t.Context(), input.Action{Kind: step.key}); err != nil {
			t.Fatal(err)
		}
		panel := m.panel()
		if panel.Focus != step.focus || !strings.Contains(panel.ASS(), step.rows) {
			t.Fatalf("focus %d, first row %d, want focus %d and %s", panel.Focus, panel.First+1, step.focus, step.rows)
		}
	}
}
