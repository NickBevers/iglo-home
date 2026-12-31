package app

import (
	"context"
	"image"
	"testing"
	"time"

	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

func TestCatalogSearchKeepsSelectionAfterOpeningResult(t *testing.T) {
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 10)}
	actions := make(chan input.Action, 10)
	queries := make(chan string, 5)
	opened := make(chan string, 5)
	detail := func(title string) catalogEntry {
		return link(title, "", func(context.Context) (catalogPage, error) {
			opened <- title
			return catalogPage{title: title}, nil
		})
	}
	root := searchPage(func(query string) catalogLoader {
		return func(context.Context) (catalogPage, error) {
			queries <- query
			episode := detail("Matching episode")
			episode.row.Kind, episode.row.Wide = "Episode", true
			return catalogPage{entries: []catalogEntry{episode, detail("Matching film")}}, nil
		}
	})
	done := runCatalog(t, screen, root, actions)
	screen.waitForPage(t)
	actions <- input.Action{Kind: input.Text, Text: "s"}
	actions <- input.Action{Kind: input.Text, Text: "word"}
	assertReceived(t, queries, "sword")
	actions <- input.Action{Kind: input.Right}
	x := theme.SearchResultsLeft + theme.RowRadius + 2
	y := theme.SearchResultsTop + theme.SearchGroupHeight + 1
	waitFor(t, "focus on the first result", func() bool {
		frame := screen.Snapshot(image.Rect(x, y, x+1, y+1))
		return frame.RGBAAt(x, y) == theme.Focus
	})
	actions <- input.Action{Kind: input.Down}
	actions <- input.Action{Kind: input.OK}
	assertReceived(t, opened, "Matching episode")
	screen.waitForPage(t)
	actions <- input.Action{Kind: input.Back}
	actions <- input.Action{Kind: input.OK}
	assertReceived(t, opened, "Matching episode")
	actions <- input.Action{Kind: input.Back}
	actions <- input.Action{Kind: input.Back}
	actions <- input.Action{Kind: input.Back}
	assertReceived(t, queries, "swor")
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func assertReceived(t *testing.T, input <-chan string, expected string) {
	t.Helper()
	select {
	case value := <-input:
		if value != expected {
			t.Fatalf("got %q, want %q", value, expected)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %q", expected)
	}
}

func TestSplitSearchResultsOnlyShowsMatchingGroups(t *testing.T) {
	page := catalogPage{entries: []catalogEntry{
		{row: browser.Row{Title: "Edit query"}, back: true},
		{row: browser.Row{Title: "An episode", Kind: "Episode"}},
		{row: browser.Row{Title: "More"}, searchMore: true},
	}}
	groups, entries := splitSearchResults(page)
	if len(groups) != 2 || groups[0].Title != "Episodes" || groups[0].Count != 1 || groups[1].Title != "" || len(entries) != 2 || !entries[1].searchMore {
		t.Fatalf("groups %+v, entries %+v", groups, entries)
	}
}

func TestSearchPaginationKeepsMatchesAndHonorsCurrentFocus(t *testing.T) {
	film := catalogEntry{row: browser.Row{Kind: "Film", Title: "One"}}
	episode := catalogEntry{row: browser.Row{Kind: "Episode", Title: "Episode"}}
	more := catalogEntry{searchMore: true, row: browser.Row{Title: "More"}}
	page := catalogPage{entries: []catalogEntry{{row: browser.Row{Kind: "Film", Title: "Two"}}}}
	route := catalogRoute{page: catalogPage{entries: []catalogEntry{film, episode, more}}, focus: 1,
		search: &catalogSearch{inResults: true, more: true, count: 2, partial: true}}
	route.updateSearch(catalogPage{}, context.DeadlineExceeded, nil)
	if len(route.page.entries) != 3 || route.focus != 1 || !route.search.partial || route.search.notice == "" {
		t.Fatalf("failed page changed results or hid the error: %+v", route)
	}
	route.search.more = true
	route.updateSearch(page, nil, nil)
	if len(route.rows) != 3 || route.focus != 2 || route.rows[route.focus].Title != "Episode" ||
		!route.search.inResults || route.search.partial || route.search.count != 3 {
		t.Fatalf("next page did not retain the selected episode: %+v", route)
	}
}
