package app

import (
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

// thing is a tile, card, row or button at its place. It stays the same when the
// page loads again.
type thing struct {
	key, target, action string
	row                 gamehome.Row
	at                  int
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
	page   time.Time           // with the buttons in its header
	layout time.Time           // since when nothing has gone or moved below the header
	things []thing             // in the order of the entries
	since  map[thing]time.Time // when it came, or an answer gave it the focus
	view   inView
	shown  map[thing]time.Time // when it came into view, for what is there now
	focus  thing               // what OK acts on when nothing else has the keys
	typing bool                // the keyboard of the search has them
	typed  time.Time           // since when, if no key led there
	keyed  bool                // a key came since the last look
}

func (p *catalogPage) things() (all []thing) {
	if p.gameHome == nil {
		for i, entry := range p.entries {
			if entry.key == versionsKey {
				i = -1 // it stays below the title when cards come
			}
			all = append(all, thing{key: entry.key, target: entry.target, action: entry.row.Title, at: i})
		}
		return all
	}
	all = append(all, thing{}) // Search
	for row, items := range p.gameHome.Rows {
		for i := range items {
			all = append(all, thing{key: items[i].Key, action: items[i].Action, row: gamehome.Row(row), at: i})
		}
	}
	for i := range p.gameHome.Groups {
		all = append(all, p.groupThing(i))
	}
	if p.gameHome.Surprises() {
		all = append(all, p.surpriseThing())
	}
	return all
}

// surpriseThing opens a game of the category that is on screen.
func (p *catalogPage) surpriseThing() thing {
	return thing{key: "surprise", target: p.gameHome.Groups[p.gameHome.Group].Key}
}

// groupThing is the name of a category. Its games can change beside it.
func (p *catalogPage) groupThing(i int) thing {
	return thing{key: "category", target: p.gameHome.Groups[i].Key, at: i}
}

// see takes note of a page that came on screen at a time.
func (s *sight) see(depth int, r *catalogRoute, at time.Time) {
	home, game := r.page.gameHome, r.page.game
	if home == nil && game == nil && !r.page.confirms {
		*s = sight{}
		return
	}
	screen := gameScreen{depth: depth, home: home != nil}
	if game != nil {
		screen.visit, screen.save, screen.list, screen.dialog = game.visit, game.EventSave, game.List, game.Dialog
	}
	if screen != s.screen {
		*s = sight{screen: screen, page: at, layout: at}
	}
	if s.since == nil || home != s.home || game != s.game {
		things, since := r.page.things(), make(map[thing]time.Time)
		for _, one := range things {
			since[one] = at
			if before, ok := s.since[one]; ok {
				since[one] = before
			}
		}
		for _, one := range s.things {
			// Another game can take the place of the tile that loads it.
			if _, stays := since[one]; !stays && !(home != nil && one.key == gamehome.MoreKey && one.at < len(home.Rows[one.row])) {
				s.layout = at
			}
		}
		s.home, s.game, s.things, s.since = home, game, things, since
	}
	s.show(r, at)
	var now thing
	if r.focus < len(s.things) {
		now = s.things[r.focus]
	}
	if home != nil && home.Over(r.place) && !r.place.Search {
		if now = r.page.groupThing(home.Group); r.place.Level == gamehome.OnSurprise {
			now = r.page.surpriseThing()
		}
	}
	typing := home != nil && r.search != nil && !r.search.inResults
	if !s.keyed && now != s.focus {
		s.since[now] = at
	}
	if !s.keyed && typing && !s.typing {
		s.typed = at
	}
	s.focus, s.typing = now, typing
	s.keyed = false
}

// inView is the part of a page that is on screen.
type inView struct {
	home       *gamehome.State
	game       *gamePage
	row        gamehome.Row
	first, end int
}

// show takes note of what came into view. A list can have more than fits.
func (s *sight) show(r *catalogRoute, at time.Time) {
	now := inView{home: r.page.gameHome, game: r.page.game}
	if now.home != nil {
		view := gamehome.View{State: now.home, Place: r.place, Typing: r.typing()}
		now.row, now.first, now.end = view.Shown()
	} else if now.game != nil {
		view := r.gameView()
		now.first, now.end = view.Shown()
	}
	if s.shown != nil && now == s.view {
		return
	}
	shown := make(map[thing]time.Time)
	for i, one := range s.things {
		if now.home != nil && one.row == now.row {
			i = one.at
		}
		always := now.home != nil && (one.key == "" || one.key == "category" || one.key == "surprise")
		if always || now.home == nil && now.game == nil || one.row == now.row && i >= now.first && i < now.end {
			if shown[one] = at; !s.shown[one].IsZero() {
				shown[one] = s.shown[one]
			}
		}
	}
	s.view, s.shown = now, shown
}

func latest(times ...time.Time) (last time.Time) {
	for _, one := range times {
		if one.After(last) {
			last = one
		}
	}
	return last
}

// ready is since when a key means what has the focus.
func (s *sight) ready() time.Time {
	if s.typing {
		return latest(s.page, s.typed)
	}
	return s.since[s.focus]
}

// step is since when an arrow leads from the focus to where it leads now.
func (s *sight) step(r *catalogRoute, key input.Kind, held bool) time.Time {
	game := r.page.game
	if s.typing && searchkeys.Move(r.search.key, key) != r.search.key {
		return s.ready() // the keys stay, whatever the matches do
	}
	if home := r.page.gameHome; home != nil && home.Over(r.place) && !r.place.Search {
		return s.ready() // a category turns on its own name, and OK waits for the games below it
	}
	if game == nil {
		return latest(s.ready(), s.layout)
	}
	to, stays := game.Move(r.focus, key)
	if !stays {
		return s.ready() // to the header
	}
	// At the end it depends on the number of cards where these two lead. A held
	// arrow can take more than one step.
	next := r.focus + 1
	if key == input.Down && game.List == "" && game.Dialog == nil {
		next = r.focus + theme.GamePageColumns
	}
	ready := s.ready()
	if held || (key == input.Right || key == input.Down) && to != next {
		ready = latest(ready, s.layout)
	}
	if to < len(s.things) {
		ready = latest(ready, s.since[s.things[to]])
	}
	return ready
}

// early says that a key is older than what it acts on. For OK that is what has
// the focus, and for an arrow the step that it makes. A question also waits, so
// that there is time to read it, and takes no held arrow.
func (s *sight) early(r *catalogRoute, action input.Action, pressed time.Time, header headerControl, woken time.Time) bool {
	s.keyed = true
	if s.since == nil {
		return false
	}
	ready := s.page
	switch action.Kind {
	case input.Up, input.Down, input.Left, input.Right:
		if r.page.scene != nil {
			return false
		}
		if header == headerNone {
			ready = s.step(r, action.Kind, action.Repeat)
		}
		if pressed.Before(ready) {
			// An OK that followed meant another one.
			s.since[s.focus], s.typed = latest(s.since[s.focus], ready), latest(s.typed, ready)
			return true
		}
		return action.Repeat && r.page.game.inDialog()
	case input.OK:
		if header == headerNone {
			// An arrow can go to what is out of view, but nobody chooses that.
			if ready = s.ready(); !s.typing {
				ready = latest(ready, s.shown[s.focus])
			}
		}
		if r.page.confirms {
			ready = latest(ready, woken).Add(confirmDelay)
		}
		return pressed.Before(ready)
	}
	return false
}
