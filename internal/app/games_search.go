package app

import (
	"errors"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
)

const allConsoles = "All consoles"

// typing is what the keyboard shows, or nil when a match has the focus.
func (r *catalogRoute) typing() *gamehome.Typing {
	state := r.search
	if state == nil || state.inResults {
		return nil
	}
	return &gamehome.Typing{Scope: r.page.gameScope, Query: r.query, Key: state.key, Status: state.status, Hint: state.notice}
}

// clearGames drops the matches, so that no key can open one of an older query.
func (r *catalogRoute) clearGames() {
	r.clearSearch()
	r.page.more.end()
	r.place, r.page.gameHome, r.page.more = gamehome.Place{}, &gamehome.State{}, nil
	r.search.notice = r.scopeNote()
}

func (r *catalogRoute) scopeNote() string {
	scope := r.page.gameScope
	if scope == allConsoles {
		scope = "all consoles"
	}
	return "Titles from " + scope + "."
}

// foundGames shows the answer to the query.
func (r *catalogRoute) foundGames(page catalogPage, err error) {
	state := r.search
	r.page.notice = ""
	if err != nil {
		state.count = -1 // Search asks again
		state.jump = false
		state.status, state.notice = "Could not load results", "Check the connection, then choose Search to retry."
		if errors.Is(err, games.ErrTVToken) {
			state.notice = err.Error()
		}
		return
	}
	r.page.gameHome, r.page.entries, r.page.more, r.rows = page.gameHome, page.entries, page.more, rowsOf(page.entries)
	r.place = r.page.gameHome.Follow(r.place)
	r.focus = r.page.gameHome.Index(r.place)
	state.status, state.notice = "", ""
	r.countMatches()
	state.inResults = (state.inResults || state.jump) && state.count > 0
	state.jump = false
}

func (r *catalogRoute) countMatches() {
	state := r.search
	state.count = len(r.page.gameHome.Rows[gamehome.Matches])
	if state.count == 0 {
		state.status, state.notice = "No games match “"+strings.TrimSpace(r.query)+"”", "Try fewer letters."
		state.inResults = false
	}
}

// gameSearchStep is what a key asks of the loop, which owns the requests.
type gameSearchStep struct {
	handled bool
	stop    bool // the query changed, so a request for the old one ends
	load    catalogLoader
	delay   time.Duration
}

// moveSearch handles a key on the search page. waiting says that a request runs.
func (n *catalogNavigation) moveSearch(route *catalogRoute, action input.Action, header headerControl, hasSettings, waiting bool) (headerControl, gameSearchStep) {
	state, done := route.search, gameSearchStep{handled: true}
	if header != headerNone {
		state.jump = false
		if headerDirection(action.Kind) {
			return header.move(action, hasSettings, false), done
		}
		if action.Kind != input.Text {
			return header, gameSearchStep{}
		}
		header = headerNone
	}
	if state.inResults {
		switch action.Kind {
		case input.Left, input.Right:
			n.moveRow(route, action)
			return header, done
		case input.Up, input.Back:
			state.inResults = action.Kind == input.Up && action.Repeat
			return header, done
		case input.Down:
			return header, done
		case input.OK:
			return header, gameSearchStep{}
		case input.Text:
			state.inResults = false
		default:
			return header, gameSearchStep{}
		}
	}
	if action.Kind == input.Back {
		return header, gameSearchStep{}
	}
	if action.Kind == input.Up && route.atHeader() {
		state.jump = false
		return header.move(action, hasSettings, true), done
	}
	query, key, submit, handled := searchKey(route.query, state.key, action)
	if !handled {
		return header, gameSearchStep{}
	}
	edge := key == state.key && (action.Kind == input.Right || action.Kind == input.Down)
	changed := query != route.query
	if key != state.key {
		state.jump = false // the player went on typing
	}
	route.query, state.key = query, key
	term := strings.TrimSpace(query)
	switch {
	case changed:
		route.clearGames()
		state.jump = false
		done.stop = true
		if term != "" {
			done.load, done.delay = route.page.search(term), theme.SearchDebounce
		}
	case !submit && !edge:
	case state.count > 0:
		state.inResults = true
	case term != "" && (waiting || submit && state.count < 0):
		state.jump = true
		if submit {
			state.status, state.notice = "Searching", route.scopeNote()
			done.load = route.page.search(term)
		}
	}
	return header, done
}

// moveRow moves through a row of games or consoles.
func (n *catalogNavigation) moveRow(route *catalogRoute, action input.Action) {
	step := 1
	if action.Kind == input.Left {
		step = -1
	}
	state := route.page.gameHome
	first, end := state.Range(route.place)
	n.move(route, n.pace(action), func(focus int) int { return min(end-1, max(first, focus+step)) }, first, end)
	route.place = state.Select(route.place, route.focus)
}
