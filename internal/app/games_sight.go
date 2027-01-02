package app

import (
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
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
	film   bool   // a film, an episode or a series
	title  string // of that page
}

// sight knows since when the TV shows what a key acts on. A key from before that
// was meant for something else.
type sight struct {
	screen gameScreen
	home   *gamehome.State
	game   *gamePage
	detail *filmdetail.State
	series *filmgallery.Layout
	unseen bool                // a scroll still hides the selection of a list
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
	first  *catalogEntry       // of the matches of a search, which change in place
	// gallery knows what a list of Films and series shows completely.
	gallery *filmgallery.Screen
}

func (p *catalogPage) things() (all []thing) {
	if p.gameHome == nil {
		for i, entry := range p.entries {
			// What has a name of its own stays seen wherever a reload puts it.
			if entry.sight != "" {
				all = append(all, thing{key: entry.sight, action: entry.row.Title})
				continue
			}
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
	detail, series := r.page.detail, r.page.gallery
	film := r.sighted()
	if home == nil && game == nil && !r.page.confirms && !film {
		*s = sight{unseen: s.unseen, gallery: s.gallery}
		return
	}
	screen := gameScreen{depth: depth, home: home != nil}
	if film {
		screen.film, screen.title = true, r.page.title
	}
	if game != nil {
		screen.visit, screen.save, screen.list, screen.dialog = game.visit, game.EventSave, game.List, game.Dialog
	}
	if screen != s.screen {
		*s = sight{screen: screen, page: at, layout: at, unseen: s.unseen, gallery: s.gallery}
	}
	var first *catalogEntry
	if r.search != nil && len(r.page.entries) > 0 {
		first = &r.page.entries[0]
	}
	if s.since == nil || home != s.home || game != s.game || detail != s.detail || series != s.series || first != s.first {
		things, since := r.page.things(), make(map[thing]time.Time)
		for _, one := range things {
			since[one] = at
			if before, ok := s.since[one]; ok {
				since[one] = before
			}
		}
		for i, one := range s.things {
			// An arrow on Films and series or Music leads by place.
			if film && (i >= len(things) || things[i] != one) {
				s.layout = at
			}
			// Another game can take the place of the tile that loads it.
			if _, stays := since[one]; !stays && !(home != nil && one.key == gamehome.MoreKey && one.at < len(home.Rows[one.row])) {
				s.layout = at
			}
		}
		s.home, s.game, s.detail, s.series, s.things, s.since = home, game, detail, series, things, since
		s.first = first
		if film {
			s.view = inView{} // look again at what is there now
		}
	}
	// A scroll still hides a part of a list.
	if s.list() && s.unseen {
		return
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
	typing := r.search != nil && !r.search.inResults
	if !s.keyed && now != s.focus {
		s.since[now] = at
	}
	if !s.keyed && typing && !s.typing {
		s.typed = at
	}
	if film && !s.keyed && !typing && s.typing {
		s.layout = at // the matches took the keys from the keyboard
	}
	s.focus, s.typing = now, typing
	s.keyed = false
}

// list says that a list of Films and series is on screen.
func (s *sight) list() bool { return s.series != nil && s.series.Series == nil }

// inView is the part of a page that is on screen.
type inView struct {
	home       *gamehome.State
	game       *gamePage
	row        gamehome.Row
	first, end int
	list       listView
}

// listView is the entries on screen of a page that is a list: its tabs, what
// stays below them, and the part of the rest that the scroll shows.
type listView struct {
	tabsFirst, tabsEnd int
	tabs, fixed        int // how many entries each has
	first, end         int
}

func (v listView) shows(i int) bool {
	return i >= v.tabsFirst && i < v.tabsEnd || i >= v.tabs && i < v.tabs+v.fixed || i >= v.first && i < v.end
}

// sighted says that a key on this page of Films and series or Music does nothing
// when it is older than what it would act on. A letter of a search always counts.
func (r *catalogRoute) sighted() bool {
	return r.page.detail != nil || r.page.gallery != nil || r.search != nil && r.page.gameHome == nil
}

func (r *catalogRoute) onScreen(gallery *filmgallery.Screen) (view listView) {
	switch {
	case r.search != nil:
		view.first, view.end = r.search.layout.Whole(r.focus)
	case r.page.detail != nil:
		view.end = len(r.page.entries)
	case r.page.gallery != nil && r.page.gallery.Series != nil:
		layout := r.page.gallery
		view.tabs, view.fixed = layout.Navigation, layout.Series.ActionCount
		view.tabsFirst, view.tabsEnd = layout.NavFirst, min(layout.Navigation, layout.NavFirst+theme.FilmSeriesNavCount)
		view.first, view.end = layout.Visible(len(r.page.entries), r.focus)
	case r.page.gallery != nil:
		layout := r.page.gallery
		view.tabs, view.tabsEnd = layout.Navigation, layout.Navigation
		view.first, view.end = layout.Visible(len(r.page.entries), r.focus)
		if gallery != nil {
			view.tabsFirst, view.tabsEnd, view.first, view.end = gallery.Whole(r.rows, *layout, r.focus)
			if search := layout.SearchIndex(); layout.Pills && search >= 0 {
				view.tabs, view.fixed = search, 1 // Search is in the header
			}
		}
	}
	return view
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
	} else if r.sighted() {
		now.list = r.onScreen(s.gallery)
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
		listed := now.home == nil && now.game == nil && (!s.screen.film || now.list.shows(i))
		if always || listed || (now.home != nil || now.game != nil) && one.row == now.row && i >= now.first && i < now.end {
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
		next = r.focus + game.Columns()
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
		if s.screen.film {
			// On the keyboard only Right can leave for the matches. Without any it
			// asks for the first of those that come.
			if s.typing && (action.Kind != input.Right || len(r.page.entries) == 0 || searchkeys.Move(r.search.key, action.Kind) != r.search.key) {
				return false
			}
			ready = s.page
			if header == headerNone {
				ready = s.layout
			}
			if pressed.Before(ready) {
				s.since[s.focus] = latest(s.since[s.focus], ready) // and an OK that followed
				return true
			}
			return false
		}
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
		if s.screen.film && s.typing {
			return false // a letter
		}
		// The selection moved and the screen has not shown it yet.
		if header == headerNone && s.list() && (r.focus >= len(s.things) || s.things[r.focus] != s.focus) {
			return true
		}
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
