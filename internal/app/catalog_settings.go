package app

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/eventscene"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

type headerControl int

const (
	headerNone headerControl = iota
	headerSettings
	headerHome
)

func (h headerControl) move(action input.Action, hasSettings, fromBody bool) headerControl {
	switch h {
	case headerNone:
		if fromBody && !action.Repeat {
			if hasSettings {
				return headerSettings
			}
			return headerHome
		}
	case headerSettings:
		switch action.Kind {
		case input.Right:
			return headerHome
		case input.Down, input.Left, input.Back:
			return headerNone
		}
	case headerHome:
		switch action.Kind {
		case input.Left:
			if hasSettings {
				return headerSettings
			}
			return headerNone
		case input.Down, input.Back:
			return headerNone
		}
	}
	return h
}

func headerDirection(kind input.Kind) bool {
	switch kind {
	case input.Up, input.Down, input.Left, input.Right, input.Back, input.OK:
		return true
	}
	return false
}

// inDialog says that a dialog covers the page and its header.
func (r *catalogRoute) inDialog() bool {
	return r.page.scene != nil && r.page.scene.Step != eventscene.Browse || r.page.game.inDialog()
}

// tabsFocused says that the remote is on the groups of events, or in the header
// above them.
func (r *catalogRoute) tabsFocused() bool {
	return r.onTabs && r.page.scene != nil && !r.inDialog() && r.page.scene.Tabs()
}

func (r *catalogRoute) atHeader() bool {
	switch {
	case r.page.scene != nil:
		return !r.inDialog() && len(r.page.entries) > 0 && (r.tabsFocused() || !r.page.scene.Tabs())
	case r.page.player != nil:
		return musicplayer.Move(r.focus, len(r.page.entries), input.Up) == r.focus
	case r.page.detail != nil:
		return filmdetail.Move(r.focus, r.page.detail.Actions, input.Up) == r.focus
	case r.page.musicBrowse != nil:
		return r.page.musicBrowse.Move(len(r.rows), r.focus, input.Up) == r.focus
	case r.page.gallery != nil:
		return r.page.gallery.Move(len(r.rows), r.focus, input.Up) == r.focus
	case r.search != nil:
		if r.search.inResults {
			return r.search.layout.Move(r.focus, input.Up) == r.focus
		}
		return searchkeys.Move(r.search.key, input.Up) == r.search.key
	default:
		return r.focus == 0
	}
}
