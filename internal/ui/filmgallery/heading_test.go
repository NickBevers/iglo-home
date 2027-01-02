package filmgallery

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

var at = time.Date(2026, 12, 12, 20, 42, 0, 0, time.UTC)

func newScreen(t testing.TB) *Screen {
	t.Helper()
	screen, err := New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	screen.Clock = func() time.Time { return at }
	return screen
}

func art(width, height int, r, g, b uint8) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
	}
	return img
}

type list struct {
	page   browser.Page
	layout Layout
}

// titles makes a list behind so many names and Search.
func titles(names, count int, layout Layout) list {
	page := browser.Page{Section: "Films and series", Title: "All films", Thumbnails: map[string]image.Image{}}
	for i := range names {
		page.Rows = append(page.Rows, browser.Row{Title: fmt.Sprintf("Library %d", i+1)})
	}
	page.Rows = append(page.Rows, browser.Row{Title: "Search"})
	layout.Navigation, layout.Pills = len(page.Rows), true
	long := strings.Repeat("A very long title that goes on ", 8)
	for i := range count {
		row := browser.Row{Title: fmt.Sprintf("Title %d", i), Kind: "Film", Meta: "Film   2023", Lead: "1 h 12 min left", Detail: "2023"}
		switch i % 4 {
		case 1:
			row.Title, row.Meta, row.Lead, row.Progress = long, long, long, .4
		case 2:
			row.Watched, row.Detail = true, "2023 · Watched"
		}
		if i%5 != 3 {
			row.ArtKey = fmt.Sprint("art", i)
			if i%6 != 5 { // the last one is still on its way
				page.Thumbnails[row.ArtKey] = art(222, 333, uint8(40*i), 120, uint8(255-30*i))
			}
		}
		page.Rows = append(page.Rows, row)
	}
	layout.Total = count
	return list{page, layout}
}

func lists() map[string]list {
	found := map[string]list{
		"posters":        titles(3, 30, Layout{}),
		"wide":           titles(3, 11, Layout{Cards: Landscape}),
		"one":            titles(1, 1, Layout{}),
		"none":           titles(3, 0, Layout{Empty: &filmempty.State{Heading: "Movies", Title: "No movies yet", Body: "Titles will appear here after they’re added to this library."}}),
		"many libraries": titles(24, 9, Layout{}),
		"landing":        titles(5, 9, Layout{Landing: &Landing{ResumeEnd: 10, NextEnd: 12}}),
		"empty shelves":  titles(5, 4, Layout{Landing: &Landing{ResumeEnd: 6, NextEnd: 6, NextUnavailable: true}}),
	}
	return found
}

// every move of the remote has to leave the screen as a full draw would.
func TestFocusChangesMatchAFullDraw(t *testing.T) {
	keys := []input.Kind{input.Down, input.Right, input.Right, input.Down, input.Down, input.Down, input.Left,
		input.Up, input.Up, input.Up, input.Up, input.Right, input.Right, input.Down, input.Left, input.Up, input.Right}
	for name, test := range lists() {
		t.Run(name, func(t *testing.T) {
			screen, full := newScreen(t), newScreen(t)
			layout, page := test.layout, test.page
			frame, want := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
			focus := max(0, min(layout.Active, len(page.Rows)-1))
			screen.Draw(frame, page, layout, focus)
			check := func(step string) {
				t.Helper()
				// The same history of looks, drawn in full.
				full.own = screen.own
				full.Draw(want, page, layout, focus)
				for i := range frame.Pix {
					if frame.Pix[i] != want.Pix[i] {
						t.Fatalf("%s, focus %d: differs at %d, %d", step, focus, i/4%theme.Width, i/4/theme.Width)
					}
				}
			}
			for i, key := range keys {
				previous := focus
				layout.GridFirst, _ = layout.Visible(len(page.Rows), previous)
				focus = layout.Move(len(page.Rows), previous, key)
				layout.FollowNav(focus)
				screen.DrawFocus(frame, page, layout, previous, focus)
				check(fmt.Sprintf("key %d %v", i, key))
			}
			page.HeaderFocused = true
			screen.DrawFocus(frame, page, layout, focus, focus)
			check("header")
			page.HeaderFocused = false
			screen.DrawFocus(frame, page, layout, focus, focus)
			check("back from the header")
			for _, row := range page.Rows {
				if row.ArtKey != "" && page.Thumbnails[row.ArtKey] == nil {
					page.Thumbnails[row.ArtKey] = art(222, 333, 200, 40, 90)
					screen.DrawArtwork(frame, page, layout, focus, row.ArtKey)
					check("late artwork " + row.ArtKey)
				}
			}
		})
	}
}

func TestSceneKeepsItsLookWhileArtworkLoads(t *testing.T) {
	screen := newScreen(t)
	test := titles(1, 3, Layout{})
	frame := image.NewRGBA(display.Bounds())
	first := test.layout.Navigation
	screen.Draw(frame, test.page, test.layout, first)
	coloured := screen.own
	if coloured == plainLook() {
		t.Fatal("the artwork gave no colours")
	}
	delete(test.page.Thumbnails, "art1")
	screen.DrawFocus(frame, test.page, test.layout, first, first+1)
	if screen.own != coloured {
		t.Fatal("the look changed before the artwork was there")
	}
}

func TestLongTextStaysInItsArea(t *testing.T) {
	screen := newScreen(t)
	test := titles(3, 2, Layout{})
	first := test.layout.Navigation
	short, long := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	screen.Draw(short, test.page, test.layout, first)
	test.page.Rows[first].Title = strings.Repeat("Unbrokenword", 20)
	test.page.Rows[first].Meta = test.page.Rows[first].Title
	test.page.Rows[first].Lead = test.page.Rows[first].Title
	test.page.Thumbnails[test.page.Rows[first].ArtKey] = test.page.Thumbnails["art0"]
	screen.Draw(long, test.page, test.layout, first)
	for y := theme.HeaderBaseline + theme.HeaderSpacing; y < theme.FilmPillTop; y++ {
		for x := theme.Left + theme.EventTextWidth; x < theme.Width; x++ {
			if short.RGBAAt(x, y) != long.RGBAAt(x, y) {
				t.Fatalf("the large text reaches %d, %d", x, y)
			}
		}
	}
}

func TestPostersLeaveTheirTitleToTheArtwork(t *testing.T) {
	screen := newScreen(t)
	test := titles(1, 2, Layout{})
	frame, other := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	first := test.layout.Navigation
	screen.Draw(frame, test.page, test.layout, first)
	test.page.Rows[first].Title = "Another name"
	screen.Draw(other, test.page, test.layout, first)
	box := screen.cardBox(test.page, test.layout, first, first)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if frame.RGBAAt(x, y) != other.RGBAAt(x, y) {
				t.Fatalf("the title is on the poster at %d, %d", x, y)
			}
		}
	}
}

func TestCountHasNoDash(t *testing.T) {
	screen := newScreen(t)
	test := titles(1, 30, Layout{})
	screen.Draw(image.NewRGBA(display.Bounds()), test.page, test.layout, test.layout.Navigation)
	if screen.shown.count != "1 to 18 of 30 titles" {
		t.Fatalf("count %q", screen.shown.count)
	}
}

func BenchmarkKeyPress(b *testing.B) {
	screen := newScreen(b)
	screen.Animated = func() bool { return true }
	test := titles(3, 30, Layout{})
	for i := range test.page.Rows {
		if i >= test.layout.Navigation {
			test.page.Rows[i].ArtKey = fmt.Sprint("art", i%4)
		}
	}
	frame := image.NewRGBA(display.Bounds())
	focus := test.layout.Navigation
	screen.Draw(frame, test.page, test.layout, focus)
	b.ReportAllocs()
	for i := range b.N {
		next := test.layout.Navigation + (i+1)%theme.FilmPosterColumns
		screen.DrawFocus(frame, test.page, test.layout, focus, next)
		focus = next
	}
}

func BenchmarkSceneFrame(b *testing.B) {
	screen := newScreen(b)
	screen.Animated = func() bool { return true }
	test := titles(3, 30, Layout{})
	frame := image.NewRGBA(display.Bounds())
	screen.Draw(frame, test.page, test.layout, test.layout.Navigation)
	now := at
	b.ReportAllocs()
	for range b.N {
		now = now.Add(theme.EventFrame)
		screen.Advance(frame, now)
	}
}
