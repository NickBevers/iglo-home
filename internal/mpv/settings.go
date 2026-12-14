package mpv

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
	"github.com/NickBevers/iglo-home/internal/ui/playback/settings"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

type playbackSettings struct {
	open     bool
	audio    bool
	focus    int
	first    int
	status   string
	list     []mpvTrack
	options  []settings.Option
	revision uint64
}

func (m *playbackSettings) observe(data json.RawMessage) {
	var list []mpvTrack
	if json.Unmarshal(data, &list) != nil {
		return
	}
	m.list = list
	if m.open {
		var focused int
		if len(m.options) > 0 {
			focused = m.options[m.focus].ID
		}
		m.refresh()
		for i, option := range m.options {
			if option.ID == focused {
				m.setFocus(i)
				return
			}
		}
		m.focusActive()
	}
}

func (m *playbackSettings) refresh() {
	m.options = m.options[:0]
	kind := "audio"
	if !m.audio {
		kind = "sub"
		m.options = append(m.options, settings.Option{Label: "Off", Active: true})
	}
	counts := make(map[string]int)
	for _, track := range m.list {
		if track.Type != kind || track.ID <= 0 {
			continue
		}
		active := track.Selected && track.Selection == 0
		if active && !m.audio {
			m.options[0].Active = false
		}
		label := track.label()
		counts[label]++
		m.options = append(m.options, settings.Option{ID: track.ID, Label: label, Detail: track.detail(), Active: active})
	}
	if !m.audio && len(m.options) == 1 {
		m.options = m.options[:0]
	}
	for i := range m.options {
		option := &m.options[i]
		if counts[option.Label] > 1 {
			option.Label = fmt.Sprintf("%d. %s", option.ID, option.Label)
		}
	}
	m.focus = min(m.focus, max(0, len(m.options)-1))
	m.revision++
}

func (m *playbackSettings) setFocus(index int) {
	m.focus = min(max(0, index), max(0, len(m.options)-1))
	m.first = viewport.Reveal(m.first, m.focus, m.focus+1, theme.PlaybackSettingsRows, len(m.options))
}

func (m *playbackSettings) focusActive() {
	for i, option := range m.options {
		if option.Active {
			m.setFocus(i)
			return
		}
	}
	m.setFocus(0)
}

func (m *playbackSettings) begin() {
	m.open, m.audio, m.status, m.first = true, false, "", 0
	m.refresh()
	m.focusActive()
}

func (m *playbackSettings) end() {
	m.open = false
	m.revision++
}

func (m *playbackSettings) panel() settings.Panel {
	return settings.Panel{Audio: m.audio, Options: m.options, Focus: m.focus, First: m.first, Status: m.status}
}

func (s *session) changePlaybackSettings(ctx context.Context, action input.Action) error {
	m := &s.timeline.settings
	m.status = ""
	switch action.Kind {
	case input.Left, input.Right:
		audio := action.Kind == input.Right
		if audio != m.audio {
			m.audio, m.first = audio, 0
			m.refresh()
			m.focusActive()
		}
	case input.Up:
		m.setFocus(m.focus - 1)
	case input.Down:
		m.setFocus(m.focus + 1)
	case input.OK:
		if action.Repeat || len(m.options) == 0 {
			return nil
		}
		option := m.options[m.focus]
		if option.Active {
			return nil
		}
		property, kind := "sid", "sub"
		var value any = option.ID
		if m.audio {
			property, kind = "aid", "audio"
		} else if option.ID == 0 {
			value = "no"
		}
		if err := s.call(ctx, "set_property", property, value); err != nil {
			if fatal(err) != nil {
				return err
			}
			m.status = "Press OK to retry or Back to return."
			break
		}
		for i := range m.list {
			track := &m.list[i]
			if track.Type == kind && track.Selection == 0 {
				track.Selected = track.ID == option.ID
			}
		}
		m.refresh()
	default:
		return nil
	}
	m.revision++
	return nil
}

func (t mpvTrack) label() string {
	name := ""
	if tag, err := language.Parse(t.Language); err == nil && tag != language.Und {
		name = display.English.Languages().Name(tag)
	}
	title := ass.PlainText(t.Title)
	switch {
	case name == "":
		name = title
	case title != "" && !strings.EqualFold(name, title):
		name += " · " + title
	}
	if name == "" {
		name = fmt.Sprintf("Track %d", t.ID)
	}
	if t.Forced {
		name = "Forced · " + name
	}
	if t.HearingImpaired {
		name = "SDH · " + name
	}
	runes := []rune(name)
	if len(runes) > 30 {
		name = string(runes[:29]) + "…"
	}
	return name
}

func (t mpvTrack) detail() string {
	if t.Type != "audio" {
		return ""
	}
	switch t.ChannelCount {
	case 0:
		return ""
	case 1:
		return "Mono"
	case 2:
		return "Stereo"
	default:
		return fmt.Sprintf("%d channels", t.ChannelCount)
	}
}
