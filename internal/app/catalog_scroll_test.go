package app

import (
	"context"
	"image"
	"testing"

	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/catalogsearch"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
)

func TestMusicScrollWaitsForOppositeEdge(t *testing.T) {
	const pitch = theme.MusicBrowseSongHeight + theme.MusicBrowseGap
	const visible = (theme.Bottom - theme.MusicBrowseTop + theme.MusicBrowseGap) / pitch
	root := func(context.Context) (catalogPage, error) {
		page := catalogPage{title: "Songs", initialFocus: visible - 1}
		for range visible + 4 {
			page.entries = append(page.entries, catalogEntry{row: browser.Row{Title: "Song"}})
		}
		return musicPage(page, 1), nil
	}
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 2)}
	actions := make(chan input.Action, 1)
	done := runCatalog(t, screen, root, actions)
	screen.waitForPage(t)
	move := func(kind input.Kind, wantY int) {
		t.Helper()
		actions <- input.Action{Kind: kind}
		x := theme.Left + theme.RowRadius + 1
		waitFor(t, "focus at the expected screen position", func() bool {
			frame := screen.Snapshot(image.Rect(x, wantY, x+1, wantY+1))
			return frame.RGBAAt(x, wantY) == theme.Focus
		})
	}
	last := theme.Bottom - theme.MusicBrowseSongHeight
	move(input.Down, last)
	for row := 1; row < visible; row++ {
		move(input.Up, last-row*pitch)
	}
	move(input.Up, theme.MusicBrowseTop)
	move(input.Down, theme.MusicBrowseTop+pitch)
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSeriesScrollKeepsVisibleRowsInReverse(t *testing.T) {
	const rows = theme.FilmSeriesRows
	layout := &filmgallery.Layout{Navigation: 2, Series: &filmgallery.Series{ActionCount: 1}}
	first := layout.Navigation + layout.Series.ActionCount
	count := first + rows + 3
	route := catalogRoute{page: catalogPage{gallery: layout}, rows: make([]browser.Row, count), focus: first + rows - 1}
	move := func(kind input.Kind, wantFirst int) {
		t.Helper()
		previous := route.moveFocus(layout.Move(count, route.focus, kind))
		if got, _ := layout.Visible(count, route.focus); got != wantFirst {
			t.Fatalf("from %d to %d, first item = %d, want %d", previous, route.focus, got, wantFirst)
		}
	}
	move(input.Right, first+1) // episodes stand side by side
	for range rows - 1 {
		move(input.Left, first+1)
	}
	move(input.Left, first)
	move(input.Right, first)
}

// Two lines of cards are complete, so the shelf follows from the third line, and
// the pills keep the line that the viewer left.
func TestFilmShelfFollowsPastTheSecondLine(t *testing.T) {
	layout := &filmgallery.Layout{Navigation: 5, Pills: true, Cards: filmgallery.Landscape}
	first, columns := layout.Navigation, layout.Columns()
	count := first + 4*columns
	route := catalogRoute{page: catalogPage{gallery: layout}, rows: make([]browser.Row, count), focus: first}
	for _, step := range []struct {
		key   input.Kind
		first int
	}{
		{input.Down, first}, {input.Down, first + columns}, {input.Right, first + columns}, {input.Back, first + columns},
		{input.Down, first + columns}, {input.Up, first + columns}, {input.Up, first},
	} {
		previous := route.moveFocus(layout.Move(count, route.focus, step.key))
		if got, _ := layout.Visible(count, route.focus); got != step.first {
			t.Fatalf("%v from %d to %d, first item = %d, want %d", step.key, previous, route.focus, got, step.first)
		}
	}
}

func TestSearchKeepsScrolledResultsOnReverse(t *testing.T) {
	layout := catalogsearch.NewLayout([]catalogsearch.Group{{Title: "Films", Count: 10}, {Title: "Episodes", Count: 12, Compact: true}})
	route := catalogRoute{search: &catalogSearch{layout: layout}}
	for range 8 {
		route.moveFocus(route.search.layout.Move(route.focus, input.Down))
	}
	offset := route.search.layout.Scroll(route.focus)
	route.moveFocus(route.search.layout.Move(route.focus, input.Up))
	if offset == 0 || route.search.layout.Scroll(route.focus) != offset {
		t.Fatal("moving back through visible search results shifted the viewport")
	}
}
