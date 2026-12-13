package app

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

func (r *catalogRoute) atHeader() bool {
	switch {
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
