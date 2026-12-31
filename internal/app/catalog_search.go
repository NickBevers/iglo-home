package app

import (
	"context"
	"errors"
	"image"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/catalogsearch"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

type catalogSearch struct {
	layout         catalogsearch.Layout
	key            int
	inResults      bool
	jump           bool
	more           bool
	partial        bool
	count          int
	status, notice string
}

func (r *catalogRoute) searchView(section string, art map[string]image.Image) catalogsearch.View {
	state := r.search
	notice := state.notice
	if r.page.notice != "" {
		notice = r.page.notice
	}
	if r.failed != "" {
		notice = r.failed
	}
	return catalogsearch.View{
		GameScope: r.page.gameScope, Music: section == "Music" || section == "Iglo Music",
		Query: r.query, Count: state.count, Partial: state.partial, Key: state.keyFocus(), Focus: state.resultFocus(r.focus), Selected: r.focus,
		Status: state.status, Notice: notice, Rows: r.rows, Art: art, Layout: state.layout,
	}
}

func (s *catalogSearch) keyFocus() int {
	if s.inResults {
		return -1
	}
	return s.key
}

func (s *catalogSearch) resultFocus(focus int) int {
	if !s.inResults {
		return -1
	}
	return focus
}

func (r *catalogRoute) updateSearch(page catalogPage, err error, screen *catalogsearch.Screen) {
	state := r.search
	more, wasInResults := state.more, state.inResults
	state.more = false
	state.status, state.notice = "", ""
	r.page.notice = ""
	if err != nil {
		if errors.Is(err, games.ErrTVToken) {
			state.status, state.notice = "Could not load results", games.ErrTVToken.Error()
			return
		}
		if more {
			state.notice = "Could not load more matches. Choose More to retry."
			return
		}
		state.count = -1
		state.status, state.notice = "Could not load results", "Check the connection, then choose Search to retry."
		return
	}
	nextFocus := 0
	if more {
		page, nextFocus = appendSearchPage(r.page.entries, r.focus, page)
	}
	state.count = 0
	state.partial = false
	groups, entries := splitSearchResults(page)
	var previousScroll int
	if more {
		previousScroll = state.layout.Scroll(r.focus)
	}
	r.focus, state.inResults = nextFocus, false
	r.page.entries = entries
	r.rows = make([]browser.Row, len(entries))
	for i, entry := range entries {
		r.rows[i] = entry.row
		r.rows[i].ArtKey = entry.artID
		if entry.searchMore {
			state.partial = page.gallery == nil || page.gallery.Total == 0
		} else {
			state.count++
		}
	}
	layout := screen.Layout(groups, r.rows)
	if more {
		layout.ScrollY = previousScroll
	}
	state.layout = layout
	if page.gallery != nil {
		state.count = max(state.count, page.gallery.Total)
	}
	if len(entries) == 0 {
		state.status, state.notice = "No results", "Try a different search term."
		if page.gallery != nil && page.gallery.Empty != nil && page.gallery.Empty.Title == "Scanning the library" {
			state.count = -1
			state.status, state.notice = page.gallery.Empty.Title, page.gallery.Empty.Body
		}
	}
	state.inResults = (more && wasInResults || !more && state.jump) && len(entries) > 0
	r.focus = clamp(r.focus, len(entries))
}

// Keep earlier results available when loading a cursor. Regroup both pages so
// newly loaded titles and episodes join their existing sections.
func appendSearchPage(previous []catalogEntry, selected int, page catalogPage) (catalogPage, int) {
	var oldTitles, oldEpisodes, newTitles int
	old := make([]catalogEntry, 0, len(previous)+len(page.entries))
	for _, entry := range previous {
		if entry.searchMore {
			continue
		}
		if entry.row.Kind == "Episode" {
			oldEpisodes++
		} else {
			oldTitles++
		}
		old = append(old, entry)
	}
	for _, entry := range page.entries {
		if entry.back || entry.searchMore {
			continue
		}
		if entry.row.Kind != "Episode" {
			newTitles++
		}
	}
	page.entries = append(old, page.entries...)
	next := oldTitles
	if newTitles == 0 {
		next += oldEpisodes
	}
	if !previous[selected].searchMore {
		next = selected
		if previous[selected].row.Kind == "Episode" {
			next += newTitles
		}
	}
	return page, next
}

func splitSearchResults(page catalogPage) ([]catalogsearch.Group, []catalogEntry) {
	var groups []catalogsearch.Group
	var entries []catalogEntry
	appendGroup := func(title string, compact bool, matches []catalogEntry) {
		if len(matches) > 0 {
			groups = append(groups, catalogsearch.Group{Title: title, Compact: compact, Count: len(matches), Wide: page.gameScope != ""})
			entries = append(entries, matches...)
		}
	}
	if page.musicBrowse != nil {
		for _, shelf := range page.musicBrowse.Shelves {
			appendGroup(shelf.Title, true, page.entries[shelf.Start:shelf.End])
		}
		return groups, entries
	}
	var titles, episodes, more []catalogEntry
	for _, entry := range page.entries {
		switch {
		case entry.back:
		case entry.searchMore:
			more = append(more, entry)
		case entry.row.Kind == "Episode":
			episodes = append(episodes, entry)
		default:
			titles = append(titles, entry)
		}
	}
	if page.gameScope != "" {
		appendGroup("Games", true, titles)
	} else {
		appendGroup("Films and series", false, titles)
	}
	appendGroup("Episodes", true, episodes)
	appendGroup("", true, more)
	return groups, entries
}

func startCatalogSearch(ctx context.Context, loader catalogLoader, delay time.Duration) <-chan catalogResult {
	result := make(chan catalogResult, 1)
	go func() {
		if delay > 0 {
			wait := time.NewTimer(delay)
			defer wait.Stop()
			select {
			case <-ctx.Done():
				return
			case <-wait.C:
			}
		}
		page, err := loader(ctx)
		result <- catalogResult{page, err}
	}()
	return result
}

// searchKey updates the keyboard and query. The catalog loop owns the network
// requests so it can cancel them when the query or route changes.
func searchKey(query string, focus int, action input.Action) (string, int, bool, bool) {
	switch action.Kind {
	case input.Left, input.Right, input.Up, input.Down:
		focus = searchkeys.Move(focus, action.Kind)
	case input.PlayPause:
		query = addQuery(query, " ")
		focus = searchkeys.Submit
	case input.Text:
		query = addQuery(query, action.Text)
		focus = searchkeys.Submit
	case input.OK:
		switch key := searchkeys.Key(focus); key {
		case "Search":
			return query, focus, true, true
		case "Delete":
			query = deleteRune(query)
		case "Space":
			query = addQuery(query, " ")
		default:
			query = addQuery(query, key)
		}
	case input.Back:
		if query == "" {
			return query, focus, false, false
		}
		query = deleteRune(query)
	default:
		return query, focus, false, false
	}
	return query, focus, false, true
}

func (r *catalogRoute) clearSearch() {
	r.page.entries, r.rows, r.focus = nil, nil, 0
	state := r.search
	state.layout, state.inResults, state.more = catalogsearch.Layout{}, false, false
	r.page.notice, r.failed = "", ""
	state.count = -1
	state.status, state.notice = "Matches appear as you type", ""
	if strings.TrimSpace(r.query) != "" {
		state.status = "Searching"
	}
}

func addQuery(query, text string) string {
	size := utf8.RuneCountInString(query)
	for _, r := range text {
		if size >= 120 {
			break
		}
		if unicode.IsPrint(r) {
			query += string(r)
			size++
		}
	}
	return query
}

func deleteRune(query string) string {
	_, size := utf8.DecodeLastRuneInString(query)
	return query[:len(query)-size]
}
