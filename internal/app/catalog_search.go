package app

import (
	"context"
	"image"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
		Music: section == "Music" || section == "Iglo Music",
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

func (r *catalogRoute) updateSearch(page catalogPage, err error) {
	state := r.search
	more, wasInResults := state.more, state.inResults
	state.more = false
	state.status, state.notice = "", ""
	r.page.notice = ""
	if err != nil {
		if more {
			state.notice = "Could not load more matches. Choose More to retry."
			return
		}
		state.count = -1
		state.status, state.notice = "Could not load results", "Check the connection, then choose Search to retry."
		return
	}
	var previous []catalogEntry
	selected := r.focus
	if more {
		previous = r.page.entries
		page = appendSearchPage(previous, page)
	}
	state.count = 0
	state.partial = false
	groups, entries := splitSearchResults(page)
	var previousScroll int
	if more {
		previousScroll = state.layout.Scroll(r.focus)
	}
	r.focus, state.inResults = 0, false
	if more {
		r.focus = sameMatch(previous, selected, entries)
	}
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
	layout := catalogsearch.NewLayout(groups)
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
func appendSearchPage(previous []catalogEntry, page catalogPage) catalogPage {
	old := make([]catalogEntry, 0, len(previous)+len(page.entries))
	for _, entry := range previous {
		if !entry.searchMore {
			old = append(old, entry)
		}
	}
	page.entries = append(old, page.entries...)
	return page
}

// sameMatch is where the selected match went. From More it is the first new one.
func sameMatch(previous []catalogEntry, selected int, entries []catalogEntry) int {
	match := func(a, b catalogEntry) bool {
		return a.key == b.key && a.row.Kind == b.row.Kind && a.row.Title == b.row.Title
	}
	was := previous[selected]
	return max(0, slices.IndexFunc(entries, func(entry catalogEntry) bool {
		if !was.searchMore {
			return match(entry, was)
		}
		return !slices.ContainsFunc(previous, func(old catalogEntry) bool { return match(entry, old) })
	}))
}

func splitSearchResults(page catalogPage) ([]catalogsearch.Group, []catalogEntry) {
	var groups []catalogsearch.Group
	var entries []catalogEntry
	appendGroup := func(title string, compact bool, matches []catalogEntry) {
		if len(matches) > 0 {
			groups = append(groups, catalogsearch.Group{Title: title, Compact: compact, Count: len(matches)})
			entries = append(entries, matches...)
		}
	}
	if page.musicBrowse != nil {
		for _, shelf := range page.musicBrowse.Shelves {
			appendGroup(shelf.Title, true, page.entries[shelf.Start:shelf.End])
		}
		return groups, entries
	}
	var more []catalogEntry
	kinds := [...]struct{ kind, title string }{{"Series", "Series"}, {"Film", "Movies"}, {"Season", "Seasons"}, {"Episode", "Episodes"}}
	var matches [len(kinds)][]catalogEntry
	for _, entry := range page.entries {
		if entry.searchMore {
			more = append(more, entry)
			continue
		}
		// A match of no known kind is shown with the films.
		at := 1
		for i, kind := range kinds {
			if entry.row.Kind == kind.kind {
				at = i
			}
		}
		matches[at] = append(matches[at], entry)
	}
	for i, kind := range kinds {
		appendGroup(kind.title, kind.kind == "Episode", matches[i])
	}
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
