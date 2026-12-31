package app

import (
	"errors"
	"slices"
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
	r.place, r.page.gameHome = gamehome.Place{}, &gamehome.State{}
	scope := r.page.gameScope
	if scope == allConsoles {
		scope = "all consoles"
	}
	r.search.notice = "Titles from " + scope + "."
}

// foundGames shows the answer to the query, or adds the games that More asked for.
func (r *catalogRoute) foundGames(page catalogPage, err error) {
	state := r.search
	more := state.more
	state.more, r.page.notice = false, ""
	switch {
	case err != nil && more:
		state.notice = "Could not load more matches. Choose More to retry."
		if errors.Is(err, games.ErrTVToken) {
			state.notice = err.Error()
		}
		return
	case err != nil:
		state.count = -1 // Search asks again
		state.jump = false
		state.status, state.notice = "Could not load results", "Check the connection, then choose Search to retry."
		if errors.Is(err, games.ErrTVToken) {
			state.notice = err.Error()
		}
		return
	case more:
		page = addGamePage(r.page, page, gamehome.Matches)
	}
	r.page.gameHome, r.page.entries, r.rows = page.gameHome, page.entries, rowsOf(page.entries)
	r.place = r.page.gameHome.Follow(r.place)
	r.focus = r.page.gameHome.Index(r.place)
	state.count = len(page.gameHome.Rows[gamehome.Matches])
	state.status, state.notice = "", ""
	if state.count == 0 {
		state.status, state.notice = "No games match “"+strings.TrimSpace(r.query)+"”", "Try fewer letters."
	}
	state.inResults = (state.inResults || state.jump) && state.count > 0
	state.jump = false
}

// addGamePage puts the next games in the place of the item that loaded them.
func addGamePage(page, next catalogPage, row gamehome.Row) catalogPage {
	next.entries = append(slices.Clip(page.entries[:len(page.entries)-1]), next.entries[1:]...)
	items := page.gameHome.Rows[row]
	next.gameHome.Rows[row] = append(slices.Clip(items[:len(items)-1]), next.gameHome.Rows[row]...)
	return next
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
			entry := route.page.entries[route.focus]
			if !entry.searchMore {
				return header, gameSearchStep{}
			}
			if !state.more && !action.Repeat {
				state.more, state.notice = true, "Loading more matches"
				done.load = entry.open
			}
			return header, done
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
		return header.move(action, hasSettings, true), done
	}
	query, key, submit, handled := searchKey(route.query, state.key, action)
	if !handled {
		return header, gameSearchStep{}
	}
	edge := key == state.key && (action.Kind == input.Right || action.Kind == input.Down)
	changed := query != route.query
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
			state.status = "Searching"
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
