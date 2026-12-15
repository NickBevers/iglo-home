package app

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/NickBevers/iglo-home/internal/video"
)

type recentLibrary struct {
	id, cursor string
	items      []video.Item
	exhausted  bool
}

type recentFeed struct {
	client    video.Catalog
	libraries []recentLibrary
}

func (r filmRoutes) recentFeed() recentFeed {
	feed := recentFeed{client: r.client}
	for _, library := range r.libraries {
		feed.libraries = append(feed.libraries, recentLibrary{id: library.ID})
	}
	return feed
}

func (r filmRoutes) recentPage(feed recentFeed, more bool) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, remaining, err := feed.page(ctx, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		var next catalogLoader
		for _, library := range remaining.libraries {
			if len(library.items) > 0 || !library.exhausted {
				next = r.recentPage(remaining, true)
				break
			}
		}
		return r.drawList("Recently added", 2, result, next, more), nil
	}
}

// page merges ordered provider pages without throwing away items already
// fetched for the next screen. Copy the cursor positions so a loaded screen
// can be reopened without moving the original positions.
func (f recentFeed) page(ctx context.Context, limit int) (video.Page, recentFeed, error) {
	next := recentFeed{client: f.client, libraries: slices.Clone(f.libraries)}
	scanning, err := next.fill(ctx, limit)
	if err != nil {
		return video.Page{}, recentFeed{}, err
	}
	result := video.Page{Scanning: scanning}
	for len(result.Items) < limit {
		index := -1
		for i, source := range next.libraries {
			if len(source.items) != 0 && (index < 0 || source.items[0].AddedAt.After(next.libraries[index].items[0].AddedAt)) {
				index = i
			}
		}
		if index < 0 {
			break
		}
		source := &next.libraries[index]
		result.Items = append(result.Items, source.items[0])
		source.items = source.items[1:]
		if len(result.Items) < limit && len(source.items) == 0 && !source.exhausted {
			scanning, err := source.fetch(ctx, f.client, limit)
			if err != nil {
				return video.Page{}, recentFeed{}, err
			}
			result.Scanning = result.Scanning || scanning
		}
	}
	return result, next, nil
}

func (f recentFeed) fill(ctx context.Context, limit int) (bool, error) {
	var group sync.WaitGroup
	type outcome struct {
		scanning bool
		err      error
	}
	fetched := make([]outcome, len(f.libraries))
	for i := range f.libraries {
		source := &f.libraries[i]
		if len(source.items) == 0 && !source.exhausted {
			group.Go(func() {
				fetched[i].scanning, fetched[i].err = source.fetch(ctx, f.client, limit)
			})
		}
	}
	group.Wait()
	var scanning bool
	for _, result := range fetched {
		if result.err != nil {
			return false, result.err
		}
		scanning = scanning || result.scanning
	}
	return scanning, nil
}

func (l *recentLibrary) fetch(ctx context.Context, client video.Catalog, limit int) (bool, error) {
	page, err := client.RecentlyAdded(ctx, l.id, l.cursor, limit)
	if err != nil {
		return false, err
	}
	if page.Next != "" && page.Next == l.cursor {
		return false, fmt.Errorf("recently added cursor did not advance")
	}
	l.items, l.cursor = page.Items, page.Next
	l.exhausted = page.Next == "" || len(page.Items) == 0
	return page.Scanning, nil
}
