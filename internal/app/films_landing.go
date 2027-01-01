package app

import (
	"context"
	"fmt"
	"image"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/video"
)

type filmRoutes struct {
	films     *films
	client    video.Catalog
	libraries []video.Library
}

func (r filmRoutes) tabs() []catalogEntry {
	tab := func(label string, open catalogLoader) catalogEntry {
		entry := link(label, "", open)
		entry.tab, entry.key, entry.sight = true, "pill:"+label, "pill:"+label
		return entry
	}
	tabs := []catalogEntry{
		tab("Continue watching", r.list("Continue watching", 0, "", r.client.ContinueWatching)),
		tab("Next up", r.list("Next up", 1, "", r.client.NextUp)),
		tab("Recently added", r.recentPage(r.recentFeed(), false)),
	}
	for i, lib := range r.libraries {
		tabs = append(tabs, tab(lib.Name, r.library(lib, i+3, "")))
	}
	search := link("Search", "", searchPage(func(query string) catalogLoader {
		return r.searchResults(query, "")
	}))
	search.key, search.sight = "pill:search", "pill:search"
	return append(tabs, search)
}

func (r filmRoutes) searchResults(query, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := r.client.Search(ctx, query, cursor, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		page := r.films.items(r.client, "Search results", "", result)
		page.gallery = &filmgallery.Layout{Offset: result.Offset, Total: result.Total}
		if len(page.entries) == 0 && result.Scanning {
			page.gallery.Empty = &filmempty.State{Title: "Scanning the library", Body: page.notice}
		}
		if result.Next != "" && len(page.entries) > 0 {
			more := link("More", "", r.searchResults(query, result.Next))
			more.searchMore = true
			page.entries = append(page.entries, more)
		}
		return page, nil
	}
}

func (r filmRoutes) providerStatus() string {
	if r.films.Provider == nil {
		return ""
	}
	return r.films.Provider.Name() + " connected"
}

func (r filmRoutes) emptyResume() filmempty.State {
	return filmempty.State{Heading: "Continue watching", Title: "Nothing in Continue watching",
		Body: "Choose a library or Recently added to start watching.", Status: r.providerStatus()}
}

func (r filmRoutes) grid(page catalogPage, active int, more bool) catalogPage {
	tabs := r.tabs()
	page.entries = append(tabs, page.entries...)
	page.gallery.Navigation = len(tabs)
	page.gallery.Pills = true
	page.gallery.Active = active
	page.gallery.FollowNav(active)
	page.initialFocus = active
	if more && len(tabs) < len(page.entries) {
		page.initialFocus = len(tabs)
	}
	return page
}

// list shows one page of a home row. A More row follows the cursor, so the
// row does not stop at one page.
func (r filmRoutes) list(title string, active int, cursor string, fetch func(context.Context, string, int) (video.Page, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := fetch(ctx, cursor, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		var next catalogLoader
		if result.Next != "" {
			next = r.list(title, active, result.Next, fetch)
		}
		return r.drawList(title, active, result, next, cursor != ""), nil
	}
}

func (r filmRoutes) drawList(title string, active int, result video.Page, next catalogLoader, more bool) catalogPage {
	page := r.films.items(r.client, title, "", result)
	page.gallery.Cards = filmgallery.Landscape
	if len(page.entries) == 0 && !result.Scanning {
		state := filmempty.State{Heading: title, Title: "No titles yet", Status: r.providerStatus()}
		switch active {
		case 0:
			state = r.emptyResume()
		case 1:
			state.Title, state.Body = "No next episodes", "Start a series to see its next episode here."
		case 2:
			state.Title = "No recently added titles"
		}
		page.gallery.Empty = &state
	}
	applyWideArtwork(r.client, page.entries, result.Items)
	if next != nil && len(page.entries) > 0 {
		page.entries = append(page.entries, moreEntry(next))
	}
	return r.grid(page, active, more)
}

func (r filmRoutes) library(library video.Library, active int, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := r.client.Browse(ctx, library.ID, cursor, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		page := r.films.items(r.client, library.Name, "", result)
		if len(page.entries) == 0 && !result.Scanning {
			title := "No titles yet"
			switch library.Kind {
			case video.FilmLibrary:
				title = "No movies yet"
			case video.SeriesLibrary:
				title = "No series yet"
			}
			page.gallery.Empty = &filmempty.State{Heading: library.Name, Title: title,
				Body: "Titles will appear here after they’re added to this library.", Status: r.providerStatus()}
		}
		if library.Kind == video.SeriesLibrary {
			page.gallery.Cards = filmgallery.Landscape
			applyWideArtwork(r.client, page.entries, result.Items)
		}
		page.gallery.Offset, page.gallery.Total = result.Offset, result.Total
		if result.Next != "" && len(result.Items) > 0 {
			page.entries = append(page.entries, moreEntry(r.library(library, active, result.Next)))
		}
		return r.grid(page, active, cursor != ""), nil
	}
}

func moreEntry(next catalogLoader) catalogEntry {
	entry := link("More", "", next)
	entry.key, entry.sight = "more", "more"
	return entry
}

func applyWideArtwork(client video.Catalog, entries []catalogEntry, items []video.Item) {
	index := 0
	for _, item := range items {
		switch item.Kind {
		case video.Film, video.Series, video.Season, video.Episode:
			if item.HasBackdrop && item.Kind != video.Episode {
				wide := detailArtwork(client, item, video.Backdrop, item.Backdrop, image.Pt(640, 360))
				entries[index].art, entries[index].artSize, entries[index].artID = wide.art, wide.artSize, wide.artID
				entries[index].artStable = wide.artStable
				entries[index].row.Wide = true
			}
			index++
		}
	}
}

func (r filmRoutes) landing(ctx context.Context) catalogPage {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var resume, next, recent video.Page
	var resumeErr, nextErr, recentErr error
	var group sync.WaitGroup
	group.Go(func() { resume, resumeErr = r.client.ContinueWatching(ctx, "", theme.FilmResumeColumns) })
	group.Go(func() { next, nextErr = r.client.NextUp(ctx, "", theme.FilmResumeColumns) })
	group.Go(func() { recent, _, recentErr = r.recentFeed().page(ctx, theme.FilmResumeColumns) })
	group.Wait()

	page := catalogPage{title: "Films and series", entries: r.tabs()}
	layout := &filmgallery.Landing{ResumeEmpty: r.emptyResume()}
	page.gallery = &filmgallery.Layout{Navigation: len(page.entries), Active: 0, Pills: true, Landing: layout}
	appendShelf := func(shelf int, items []video.Item, preferLandscape bool) int {
		limit := theme.FilmResumeColumns
		for _, item := range items[:min(len(items), limit)] {
			entries := r.films.items(r.client, "", "", video.Page{Items: []video.Item{item}}).entries
			if len(entries) == 0 {
				continue
			}
			entry := entries[0]
			entry.key = fmt.Sprintf("%d:%s", shelf, item.ID) // a title can be on two shelves
			entry.sight = entry.key
			entry.row.Detail = strings.Replace(entry.row.Detail, "Resume at ", "Resume ", 1)
			if item.Kind == video.Episode && item.Episode > 0 && item.Resume < time.Second {
				entry.row.Detail = fmt.Sprintf("S%d E%d", item.Season, item.Episode)
			}
			if preferLandscape && item.Kind != video.Episode && (item.HasBackdrop || item.Backdrop != "") {
				entry.artID = fmt.Sprintf("%s:backdrop:%s", item.ID, item.Backdrop)
				entry.artStable = item.Backdrop != ""
				entry.artSize = image.Pt(640, 360)
				entry.art = func(ctx context.Context) (io.ReadCloser, error) {
					return r.client.Artwork(ctx, item, video.Backdrop, 640, 360)
				}
			}
			page.entries = append(page.entries, entry)
		}
		return len(page.entries)
	}
	first := page.gallery.Navigation
	layout.ResumeEnd = appendShelf(0, resume.Items, true)
	layout.NextEnd = appendShelf(1, next.Items, true)
	appendShelf(2, recent.Items, false)
	layout.ResumeUnavailable, layout.NextUnavailable, layout.LatestUnavailable = resumeErr != nil, nextErr != nil, recentErr != nil
	if first < len(page.entries) {
		page.initialFocus = first
	}
	return page
}
