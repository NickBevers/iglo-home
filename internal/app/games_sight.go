package app

import (
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
)

// thing is a tile, card, row or button at its place. It stays the same when the
// page loads again.
type thing struct {
	key, action string
	row         gamehome.Row
	at          int
}

// gameScreen tells one page from another, however often it loads.
type gameScreen struct {
	depth  int
	home   bool
	visit  *gameVisit
	save   bool
	list   string
	dialog *gamepage.Dialog
}

// sight knows since when the TV shows what a key acts on. A key from before that
// was meant for something else.
type sight struct {
	screen gameScreen
	home   *gamehome.State
	game   *gamePage
	page   time.Time // with the buttons in its header
	layout time.Time // of what lies below the header
	things []thing   // in the order of the entries
	since  map[thing]time.Time
}

func (p *catalogPage) things() (all []thing) {
	if p.gameHome == nil {
		for i, entry := range p.entries {
			all = append(all, thing{key: entry.key, action: entry.row.Title, at: i})
		}
		return all
	}
	all = append(all, thing{}) // Search
	for row, items := range p.gameHome.Rows {
		for i := range items {
			all = append(all, thing{items[i].Key, items[i].Action, gamehome.Row(row), i})
		}
	}
	return all
}

// see takes note of a page that came on screen at a time.
func (s *sight) see(depth int, page *catalogPage, at time.Time) {
	home, game := page.gameHome, page.game
	if home == nil && game == nil && !page.confirms {
		*s = sight{}
		return
	}
	screen := gameScreen{depth: depth, home: home != nil}
	if game != nil {
		screen.visit, screen.save, screen.list, screen.dialog = game.visit, game.EventSave, game.List, game.Dialog
	}
	if screen != s.screen {
		*s = sight{screen: screen, page: at, layout: at}
	} else if home == s.home && game == s.game {
		return
	}
	things, since := page.things(), make(map[thing]time.Time)
	for _, one := range things {
		since[one] = at
		if before, ok := s.since[one]; ok {
			since[one] = before
		}
	}
	// Tiles only join a list, and an arrow means the same as before.
	if game != nil && !slices.Equal(things, s.things) {
		s.layout = at
	}
	s.home, s.game, s.things, s.since = home, game, things, since
}

// early says that a key is older than what it acts on. An arrow acts on the
// header or on what lies below it, and OK on what has the focus. A question also
// waits, so that there is time to read it, and takes no held arrow.
func (s *sight) early(r *catalogRoute, action input.Action, pressed time.Time, header headerControl, woken time.Time) bool {
	if r.focus >= len(s.things) {
		return false
	}
	focus, layout := s.things[r.focus], s.layout
	ready := s.since[focus]
	if header != headerNone || r.page.gameHome != nil && r.typing() != nil {
		layout, ready = s.page, s.page
	}
	switch action.Kind {
	case input.Up, input.Down, input.Left, input.Right:
		if r.page.scene != nil || !pressed.Before(layout) {
			return action.Repeat && r.page.game.inDialog()
		}
		s.since[focus] = layout // an OK that followed meant another one
		return true
	case input.OK:
		if r.page.confirms {
			if woken.After(ready) {
				ready = woken
			}
			ready = ready.Add(confirmDelay)
		}
		return pressed.Before(ready)
	}
	return false
}
