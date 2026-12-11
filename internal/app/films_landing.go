package app

import (
	"context"
	"fmt"
	"image"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
)

type filmRoutes struct {
	films     *films
	client    *jellyfin.Client
	libraries []jellyfin.Item
}

func videoLibraries(libraries []jellyfin.Item) []jellyfin.Item {
	var result []jellyfin.Item
	for _, library := range libraries {
		switch strings.ToLower(library.CollectionType) {
		case "", "movies", "tvshows", "mixed", "boxsets":
			result = append(result, library)
		}
	}
	return result
}

func (r filmRoutes) newestLibrary() jellyfin.Item {
	for _, library := range r.libraries {
		if strings.EqualFold(library.CollectionType, "movies") {
			return library
		}
	}
	if len(r.libraries) > 0 {
		return r.libraries[0]
	}
	return jellyfin.Item{}
}

func (r filmRoutes) tabs(library jellyfin.Item) []catalogEntry {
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
		tab("Continue watching", r.list("Continue watching", 0, jellyfin.Item{}, r.client.ContinueWatching)),
		tab("Next up", r.list("Next up", 1, jellyfin.Item{}, r.client.NextUp)),
		tab("Recently added", r.list("Recently added", 2, library, func(ctx context.Context, limit int) ([]jellyfin.Item, error) {
			if latest.ID == "" {
				return nil, nil
			}
			return r.client.Latest(ctx, latest.ID, limit)
		})),
	}
	for i, lib := range r.libraries {
		tabs = append(tabs, tab(lib.Name, r.library(lib, i+3, 0)))
	}
	return append(tabs, link("Search", "", searchPage(func(query string) catalogLoader {
		return r.films.browse(r.client, "Search results", jellyfin.Browse{Query: query, Limit: filmPageSize})
	})))
}

func (r filmRoutes) grid(page catalogPage, active int, library jellyfin.Item) catalogPage {
	tabs := r.tabs(library)
	page.entries = append(tabs, page.entries...)
	page.gallery.Navigation = len(tabs)
	page.gallery.Active = active
	page.initialFocus = min(len(tabs), len(page.entries)-1)
	if len(tabs) == len(page.entries) {
		page.initialFocus = active
	}
	return page
}

func (r filmRoutes) list(title string, active int, library jellyfin.Item, fetch func(context.Context, int) ([]jellyfin.Item, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		items, err := fetch(ctx, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		return r.grid(r.films.items(r.client, title, "", items), active, library), nil
	}
}

func (r filmRoutes) library(library jellyfin.Item, active, offset int) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := r.client.Browse(ctx, jellyfin.Browse{ParentID: library.ID, Start: offset, Limit: filmPageSize})
		if err != nil {
			return catalogPage{}, err
		}
		page := r.films.items(r.client, library.Name, "", result.Items)
		page.gallery.Offset, page.gallery.Total = offset, result.TotalRecordCount
		if offset+len(result.Items) < result.TotalRecordCount && len(result.Items) > 0 {
			more := link("More", "", r.library(library, active, offset+len(result.Items)))
			page.entries = append(page.entries, more)
		}
		return r.grid(page, active, library), nil
	}
}

func (r filmRoutes) landing(ctx context.Context) catalogPage {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	latest := r.newestLibrary()
	var resume, next, recent []jellyfin.Item
	var resumeErr, nextErr, recentErr error
	var group sync.WaitGroup
	group.Go(func() { resume, resumeErr = r.client.ContinueWatching(ctx, theme.FilmResumeColumns) })
	group.Go(func() { next, nextErr = r.client.NextUp(ctx, theme.FilmResumeColumns/2) })
	if latest.ID != "" {
		group.Go(func() { recent, recentErr = r.client.Latest(ctx, latest.ID, theme.FilmResumeColumns/2) })
	}
	group.Wait()

	page := catalogPage{title: "Films and series", entries: r.tabs(jellyfin.Item{})}
	layout := &filmgallery.Landing{}
	page.gallery = &filmgallery.Layout{Navigation: len(page.entries), Active: 0, Landing: layout}
	appendShelf := func(items []jellyfin.Item, limit int) int {
		for _, item := range items[:min(len(items), limit)] {
			entries := r.films.items(r.client, "", "", []jellyfin.Item{item}).entries
			if len(entries) == 0 {
				continue
			}
			entry := entries[0]
			if item.Type == "Episode" && item.IndexNumber > 0 && item.UserData.PlaybackPositionTicks < 10_000_000 {
				entry.row.Detail = fmt.Sprintf("S%d E%d", item.ParentIndexNumber, item.IndexNumber)
			}
			if len(item.BackdropImageTags) > 0 {
				entry.artID = fmt.Sprintf("%s:backdrop:%s", item.ID, item.BackdropImageTags[0])
				entry.artSize = image.Pt(640, 360)
				entry.art = func(ctx context.Context) (io.ReadCloser, error) {
					return r.client.Backdrop(ctx, item.ID, 640, 360)
				}
			}
			page.entries = append(page.entries, entry)
		}
		return len(page.entries)
	}
	first := page.gallery.Navigation
	layout.ResumeEnd = appendShelf(resume, theme.FilmResumeColumns)
	layout.NextEnd = appendShelf(next, theme.FilmResumeColumns/2)
	appendShelf(recent, theme.FilmResumeColumns/2)
	layout.LatestLibrary = latest.Name
	layout.ResumeUnavailable, layout.NextUnavailable, layout.LatestUnavailable = resumeErr != nil, nextErr != nil, recentErr != nil
	if first < len(page.entries) {
		page.initialFocus = first
	}
	return page
}
