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

func (r filmRoutes) newestLibrary() video.Library {
	for _, library := range r.libraries {
		if library.Kind == video.FilmLibrary {
			return library
		}
	}
	if len(r.libraries) > 0 {
		return r.libraries[0]
	}
	return video.Library{}
}

func (r filmRoutes) tabs(library video.Library) []catalogEntry {
	latest := library
	if latest.ID == "" {
		latest = r.newestLibrary()
	}
	tab := func(label string, open catalogLoader) catalogEntry {
		entry := link(label, "", open)
		entry.tab = true
		return entry
	}
	tabs := []catalogEntry{
		tab("Continue watching", r.list("Continue watching", 0, video.Library{}, "", r.client.ContinueWatching)),
		tab("Next up", r.list("Next up", 1, video.Library{}, "", r.client.NextUp)),
		tab("Recently added", r.list("Recently added", 2, library, "", func(ctx context.Context, cursor string, limit int) (video.Page, error) {
			if latest.ID == "" {
				return video.Page{}, nil
			}
			return r.client.RecentlyAdded(ctx, latest.ID, cursor, limit)
		})),
	}
	for i, lib := range r.libraries {
		tabs = append(tabs, tab(lib.Name, r.library(lib, i+3, "")))
	}
	return append(tabs, link("Search", "", searchPage(func(query string) catalogLoader {
		return r.searchResults(query, "")
	})))
}

func (r filmRoutes) searchResults(query, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := r.client.Search(ctx, query, cursor, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		quoted := "“" + query + "”"
		page := r.films.items(r.client, "Results for "+quoted, "", result)
		page.gallery = &filmgallery.Layout{Navigation: 1, Active: -1, TabsOnly: true, Cards: filmgallery.Rows,
			Offset: result.Offset, Total: result.Total}
		edit := catalogEntry{back: true}
		edit.row.Title = "Edit query"
		if len(page.entries) == 0 {
			page.title = "Films and series"
			page.gallery.Empty = &filmempty.State{Heading: "Search · " + quoted, Title: "No matching titles",
				Body:   "No films, series, or episodes matched " + quoted + ". Edit your query or browse a library.",
				Action: "Edit search query", Search: true}
			if result.Scanning {
				page.gallery.Empty.Title, page.gallery.Empty.Body = "Scanning the library", page.notice
			}
			edit.row.Title = page.gallery.Empty.Action
			page.entries = []catalogEntry{edit}
			return page, nil
		}
		page.initialFocus = 1
		var groups []filmgallery.ResultGroup
		page.entries, groups = groupSearchEntries(edit, page.entries)
		if result.Next != "" {
			first := len(page.entries)
			more := link("More", "", r.searchResults(query, result.Next))
			more.searchMore = true
			page.entries = append(page.entries, more)
			groups = append(groups, filmgallery.ResultGroup{Start: first, End: first + 1})
		} else if cursor == "" && page.gallery.Total == 0 {
			page.gallery.Total = len(page.entries) - 1
		}
		page.gallery.Results = filmgallery.NewResultGroups(groups)
		return page, nil
	}
}

func groupSearchEntries(edit catalogEntry, matches []catalogEntry) ([]catalogEntry, []filmgallery.ResultGroup) {
	entries := make([]catalogEntry, 1, len(matches)+1)
	entries[0] = edit
	var groups []filmgallery.ResultGroup
	for _, kind := range []struct{ match, title string }{
		{"Series", "Series"}, {"Film", "Movies"}, {"Season", "Seasons"}, {"Episode", "Episodes"},
	} {
		start := len(entries)
		for _, match := range matches {
			if match.row.Kind == kind.match {
				entries = append(entries, match)
			}
		}
		if len(entries) > start {
			groups = append(groups, filmgallery.ResultGroup{Title: kind.title, Start: start, End: len(entries)})
		}
	}
	return entries, groups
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

func (r filmRoutes) grid(page catalogPage, active int, library video.Library, cursor string) catalogPage {
	tabs := r.tabs(library)
	page.entries = append(tabs, page.entries...)
	page.gallery.Navigation = len(tabs)
	page.gallery.SideRail = true
	page.gallery.Active = active
	page.gallery.FollowNav(active)
	page.initialFocus = active
	if cursor != "" && len(tabs) < len(page.entries) {
		page.initialFocus = len(tabs)
	}
	return page
}

// list shows one page of a home row. A More row follows the cursor, so the
// row does not stop at one page.
func (r filmRoutes) list(title string, active int, library video.Library, cursor string, fetch func(context.Context, string, int) (video.Page, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := fetch(ctx, cursor, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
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
		if result.Next != "" && len(result.Items) > 0 {
			page.entries = append(page.entries, link("More", "", r.list(title, active, library, result.Next, fetch)))
		}
		return r.grid(page, active, library, cursor), nil
	}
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
			page.entries = append(page.entries, link("More", "", r.library(library, active, result.Next)))
		}
		return r.grid(page, active, library, cursor), nil
	}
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
	latest := r.newestLibrary()
	var resume, next, recent video.Page
	var resumeErr, nextErr, recentErr error
	var group sync.WaitGroup
	group.Go(func() { resume, resumeErr = r.client.ContinueWatching(ctx, "", theme.FilmResumeColumns) })
	group.Go(func() { next, nextErr = r.client.NextUp(ctx, "", theme.FilmResumeColumns) })
	if latest.ID != "" {
		group.Go(func() { recent, recentErr = r.client.RecentlyAdded(ctx, latest.ID, "", theme.FilmResumeColumns) })
	}
	group.Wait()

	page := catalogPage{title: "Films and series", entries: r.tabs(video.Library{})}
	layout := &filmgallery.Landing{ResumeEmpty: r.emptyResume()}
	page.gallery = &filmgallery.Layout{Navigation: len(page.entries), Active: 0, SideRail: true, Landing: layout}
	appendShelf := func(items []video.Item, preferLandscape bool) int {
		limit := theme.FilmResumeColumns
		for _, item := range items[:min(len(items), limit)] {
			entries := r.films.items(r.client, "", "", video.Page{Items: []video.Item{item}}).entries
			if len(entries) == 0 {
				continue
			}
			entry := entries[0]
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
	layout.ResumeEnd = appendShelf(resume.Items, true)
	layout.NextEnd = appendShelf(next.Items, true)
	appendShelf(recent.Items, false)
	layout.LatestLibrary = latest.Name
	layout.ResumeUnavailable, layout.NextUnavailable, layout.LatestUnavailable = resumeErr != nil, nextErr != nil, recentErr != nil
	if first < len(page.entries) {
		page.initialFocus = first
	}
	return page
}
