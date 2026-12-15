package app

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/video"
)

type recentTestCatalog struct {
	video.Catalog
	pages map[string]video.Page
}

func (c recentTestCatalog) RecentlyAdded(_ context.Context, library, cursor string, _ int) (video.Page, error) {
	page, ok := c.pages[library+"/"+cursor]
	if !ok {
		return video.Page{}, fmt.Errorf("unexpected library or cursor %s/%s", library, cursor)
	}
	return page, nil
}

func TestRecentlyAddedMergesLibrariesAcrossPages(t *testing.T) {
	item := func(title string, kind video.Kind, stamp int64) video.Item {
		return video.Item{ID: title, Kind: kind, AddedAt: time.Unix(stamp, 0)}
	}
	routes := filmRoutes{
		libraries: []video.Library{{ID: "movies"}, {ID: "anime"}, {ID: "series"}},
		client: recentTestCatalog{pages: map[string]video.Page{
			"movies/":     {Items: []video.Item{item("film", video.Film, 40), item("older film", video.Film, 10)}},
			"anime/":      {},
			"series/":     {Items: []video.Item{item("new episode", video.Episode, 50)}, Next: "next"},
			"series/next": {Items: []video.Item{item("other episode", video.Episode, 30)}},
		}},
	}
	check := func(feed recentFeed, want ...string) recentFeed {
		t.Helper()
		result, next, err := feed.page(t.Context(), 2)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, item := range result.Items {
			titles = append(titles, item.ID)
		}
		if !slices.Equal(titles, want) {
			t.Fatalf("recent IDs = %v, want %v", titles, want)
		}
		return next
	}
	feed := routes.recentFeed()
	next := check(feed, "new episode", "film")
	check(next, "other episode", "older film")
	check(next, "other episode", "older film")
}
