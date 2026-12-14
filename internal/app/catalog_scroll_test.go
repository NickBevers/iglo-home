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

func TestFilmScrollKeepsVisibleRowsThroughRailAndReverse(t *testing.T) {
	for _, test := range []struct {
		name   string
		layout filmgallery.Layout
		rows   int
	}{
		{"Landscape", filmgallery.Layout{Navigation: 5, SideRail: true, Cards: filmgallery.Landscape}, 2},
		{"Episodes", filmgallery.Layout{Navigation: 2, Series: &filmgallery.Series{ActionCount: 1}}, theme.FilmSeriesRows},
	} {
		t.Run(test.name, func(t *testing.T) {
			layout := &test.layout
			first := layout.Navigation
			if layout.Series != nil {
				first += layout.Series.ActionCount
			}
			columns := layout.Columns()
			count := first + (test.rows+3)*columns
			route := catalogRoute{page: catalogPage{gallery: layout}, rows: make([]browser.Row, count), focus: first + (test.rows-1)*columns}
			move := func(kind input.Kind, wantFirst int) {
				t.Helper()
				previous := route.moveFocus(layout.Move(count, route.focus, kind))
				if got, _ := layout.Visible(count, route.focus); got != wantFirst {
					t.Fatalf("from %d to %d, first item = %d, want %d", previous, route.focus, got, wantFirst)
				}
			}
			move(input.Down, first+columns)
			if layout.SideRail {
				move(input.Left, first+columns)
				move(input.Right, first+columns)
			}
			for range test.rows - 1 {
				move(input.Up, first+columns)
			}
			move(input.Up, first)
			move(input.Down, first)
		})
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
