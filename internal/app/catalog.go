package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

type catalogLoader func(context.Context) (catalogPage, error)
type catalogAction func(context.Context, <-chan input.Action) error

type catalogPage struct {
	refresh       time.Duration
	title, notice string
	entries       []catalogEntry
	search        func(string) catalogLoader
}

type catalogEntry struct {
	reload  bool
	row     browser.Row
	open    catalogLoader
	run     catalogAction
	artID   string
	artSize image.Point
	art     func(context.Context) (io.ReadCloser, error)
}

type catalogRoute struct {
	loader catalogLoader
	page   catalogPage
	rows   []browser.Row
	focus  int
	query  string
}

type catalogResult struct {
	page catalogPage
	err  error
}

type catalogContext struct {
	display display.Display
	frame   *image.RGBA
	actions <-chan input.Action
	control func(context.Context, input.Kind) error
}

const coverLimit = 2 << 20

func (c catalogContext) run(ctx context.Context, section string, root catalogLoader) (bool, error) {
	renderer, err := browser.New()
	if err != nil {
		return false, err
	}
	cache := artwork.New(12 << 20)
	clock := time.NewTimer(untilNextMinute(time.Now()))
	refresh := time.NewTimer(time.Hour)
	refresh.Stop()
	defer refresh.Stop()
	var refreshAt <-chan time.Time
	schedule := func(after time.Duration) {
		refresh.Stop()
		refreshAt = nil
		if after > 0 {
			refresh.Reset(after)
			refreshAt = refresh.C
		}
	}
	var refreshing bool
	defer clock.Stop()
	routes := []catalogRoute{{loader: root}}
	var pending <-chan catalogResult
	var cancelLoad, cancelArt context.CancelFunc = func() {}, func() {}
	defer func() { cancelLoad(); cancelArt() }()
	var cover <-chan []byte
	var poster image.Image

	current := func() *catalogRoute { return &routes[len(routes)-1] }
	view := func() browser.Page {
		route := current()
		page := route.page
		notice := page.notice
		if pending != nil && !refreshing {
			notice = "Loading"
		}
		return browser.Page{Section: section, Title: page.title, Notice: notice, Rows: route.rows, Query: route.query, Typing: page.search != nil}
	}
	paint := func() error {
		return c.display.Present(c.frame, renderer.Draw(c.frame, view(), current().focus, poster, time.Now()))
	}
	load := func() {
		schedule(0)
		refreshing = false
		cancelLoad()
		cancelArt()
		poster, cover = nil, nil
		loader := current().loader
		loading, cancel := context.WithCancel(ctx)
		cancelLoad = cancel
		result := make(chan catalogResult, 1)
		pending = result
		go func() {
			page, err := loader(loading)
			result <- catalogResult{page, err}
		}()
	}
	push := func(loader catalogLoader, title string) {
		routes = append(routes, catalogRoute{loader: loader, page: catalogPage{title: title}})
		load()
	}
	pickArt := func() {
		cancelArt()
		cover, poster = nil, nil
		route := current()
		if route.focus >= len(route.page.entries) {
			return
		}
		entry := route.page.entries[route.focus]
		if entry.art == nil {
			return
		}
		if cached, err := cache.Get(entry.artID, mediaArtSize(entry), func() (io.ReadCloser, error) {
			return nil, errCoverMiss
		}); err == nil {
			poster = cached
			return
		}
		loading, cancel := context.WithCancel(ctx)
		cancelArt = cancel
		result := make(chan []byte, 1)
		cover = result
		go func() {
			file, err := entry.art(loading)
			if err != nil {
				result <- nil
				return
			}
			defer file.Close()
			data, err := io.ReadAll(io.LimitReader(file, coverLimit+1))
			if err != nil || len(data) > coverLimit {
				result <- nil
				return
			}
			result <- data
		}()
	}
	routes[0].page.title = section
	load()
	if err := paint(); err != nil {
		return false, err
	}

	for {
		select {
		case <-ctx.Done():
			return false, nil
		case <-clock.C:
			if err := c.display.Present(c.frame, renderer.DrawTime(c.frame, time.Now())); err != nil {
				return false, err
			}
			clock.Reset(untilNextMinute(time.Now()))
		case <-refreshAt:
			loader := current().loader
			loading, cancel := context.WithCancel(ctx)
			cancelLoad()
			cancelLoad = cancel
			result := make(chan catalogResult, 1)
			pending, refreshing = result, true
			refreshAt = nil
			go func() { page, err := loader(loading); result <- catalogResult{page, err} }()
		case result := <-pending:
			wasRefreshing := refreshing
			refreshing = false
			pending = nil
			route := current()
			if wasRefreshing && result.err != nil {
				schedule(route.page.refresh)
				continue
			}
			before := view()
			beforeFocus := route.focus
			oldArt := selectedArt(route)
			if result.err != nil {
				route.page = catalogPage{title: route.page.title, notice: result.err.Error(), entries: []catalogEntry{
					{row: browser.Row{Title: "Retry"}, reload: true},
				}}
				route.focus = 0
			} else {
				route.page = result.page
				route.focus = clamp(route.focus, len(route.page.entries))
			}
			route.rows = make([]browser.Row, len(route.page.entries))
			for i, entry := range route.page.entries {
				route.rows[i] = entry.row
			}
			schedule(route.page.refresh)
			if !wasRefreshing || oldArt != selectedArt(route) {
				pickArt()
			}
			if wasRefreshing && beforeFocus == route.focus {
				changes := renderer.DrawChanges(c.frame, before, view(), route.focus, poster)
				if oldArt != selectedArt(route) {
					changes = append(changes, renderer.DrawDetails(c.frame, view(), route.focus, poster))
				}
				if len(changes) > 0 {
					if err := c.display.Present(c.frame, changes...); err != nil {
						return false, err
					}
				}
				continue
			}
			if err := paint(); err != nil {
				return false, err
			}
		case data := <-cover:
			cover = nil
			if len(data) == 0 {
				continue
			}
			route := current()
			entry := route.page.entries[route.focus]
			poster, _ = cache.Get(entry.artID, mediaArtSize(entry), func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(data)), nil
			})
			if err := c.display.Present(c.frame, renderer.DrawDetails(c.frame, view(), route.focus, poster)); err != nil {
				return false, err
			}
		case action, ok := <-c.actions:
			if !ok {
				return false, nil
			}
			route := current()
			if route.page.search != nil && pending == nil {
				query, focus, submit, handled := searchInput(route.query, route.focus, action)
				if handled {
					previousFocus, previousQuery := route.focus, route.query
					route.query, route.focus = query, focus
					if submit && strings.TrimSpace(query) != "" {
						push(route.page.search(strings.TrimSpace(query)), "Search results")
						if err := paint(); err != nil {
							return false, err
						}
					} else {
						damage := renderer.DrawSearchInput(c.frame, view(), previousFocus, focus, previousQuery != query)
						if len(damage) > 0 {
							if err := c.display.Present(c.frame, damage...); err != nil {
								return false, err
							}
						}
					}
					continue
				}
			}
			switch action.Kind {
			case input.PlayPause, input.Next, input.Previous, input.Stop:
				if c.control == nil {
					continue
				}
				if err := c.control(ctx, action.Kind); err != nil {
					route.page.notice = err.Error()
					if err := paint(); err != nil {
						return false, err
					}
				} else if route.page.refresh > 0 {
					schedule(time.Millisecond)
				}
			case input.Home:
				return true, nil
			case input.Back, input.Left:

				if len(routes) == 1 {
					return false, nil
				}
				cancelLoad()
				pending = nil
				refreshing = false
				routes = routes[:len(routes)-1]
				schedule(current().page.refresh)
				pickArt()
				if err := paint(); err != nil {
					return false, err
				}
			case input.Up, input.Down:
				if pending != nil && !refreshing {
					continue
				}
				step := 1
				if action.Kind == input.Up {
					step = -1
				}
				next := clamp(route.focus+step, len(route.page.entries))
				if next == route.focus {
					continue
				}
				previous := route.focus
				route.focus = next
				pickArt()
				damage := renderer.DrawFocus(c.frame, view(), previous, next)
				if poster != nil {
					renderer.DrawDetails(c.frame, view(), next, poster)
				}
				if err := c.display.Present(c.frame, damage...); err != nil {
					return false, err
				}

			case input.OK, input.Right:
				if pending != nil && !refreshing {
					continue
				}
				if len(route.page.entries) > 0 {
					entry := route.page.entries[route.focus]
					if entry.reload {
						load()
					} else if entry.open != nil {
						push(entry.open, entry.row.Title)
					} else if entry.run != nil && action.Kind == input.OK {
						err := entry.run(ctx, c.actions)
						if errors.Is(err, display.ErrRestore) {
							return false, err
						}
						if errors.Is(err, errReturnHome) {
							return true, nil
						}
						if err != nil && ctx.Err() == nil {
							route.page.notice = err.Error()
						} else if ctx.Err() == nil {
							load()
						}
					}
				}
				if err := paint(); err != nil {
					return false, err
				}
			}
		}
	}
}

var errCoverMiss = errors.New("cover not cached")

func addQuery(query, text string) string {
	for _, r := range text {
		if unicode.IsPrint(r) && utf8.RuneCountInString(query) < 120 {
			query += string(r)
		}
	}
	return query
}

func searchInput(query string, focus int, action input.Action) (string, int, bool, bool) {
	switch action.Kind {
	case input.Left:
		if focus%searchkeys.Columns != 0 {
			focus--
		}
	case input.Right:
		if focus%searchkeys.Columns < searchkeys.Columns-1 && focus < searchkeys.Submit {
			focus++
		}
	case input.Up:
		if focus >= searchkeys.Columns {
			focus -= searchkeys.Columns
		}
	case input.Down:
		if focus/searchkeys.Columns < searchkeys.Submit/searchkeys.Columns {
			focus = min(focus+searchkeys.Columns, searchkeys.Submit)
		}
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

func deleteRune(query string) string {
	_, size := utf8.DecodeLastRuneInString(query)
	return query[:len(query)-size]
}

func selectedArt(route *catalogRoute) string {
	if route.focus >= len(route.page.entries) {
		return ""
	}
	return route.page.entries[route.focus].artID
}

func mediaArtSize(entry catalogEntry) image.Point {
	if entry.artSize != (image.Point{}) {
		return entry.artSize
	}
	return image.Pt(theme.BrowserPosterWidth, theme.BrowserPosterHeight)
}
