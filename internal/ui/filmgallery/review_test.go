package filmgallery

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

func manyCovers(count int) list {
	test := titles(3, count, Layout{})
	for i := test.layout.Navigation; i < len(test.page.Rows); i++ {
		key := fmt.Sprint("cover", i)
		test.page.Rows[i].ArtKey = key
		test.page.Thumbnails[key] = art(222, 333, uint8(5*i), 90, 200)
	}
	return test
}

func TestPicturesStayWithinTheirBytesAndKeepTheirColours(t *testing.T) {
	screen := newScreen(t)
	test := manyCovers(80)
	size := image.Pt(theme.FilmPosterCardWidth, theme.FilmPosterCardHeight)
	for i := test.layout.Navigation; i < len(test.page.Rows); i++ {
		screen.lookOf(test.page, test.page.Rows[i].ArtKey)
		screen.picture(test.page, test.page.Rows[i].ArtKey, size)
		if screen.bytes > theme.FilmPictureBytes {
			t.Fatalf("%d bytes of pictures", screen.bytes)
		}
	}
	first := test.page.Rows[test.layout.Navigation].ArtKey
	if _, kept := screen.pictures[first]; kept || len(screen.pictures) < 20 {
		t.Fatalf("kept %d pictures, the oldest %v", len(screen.pictures), kept)
	}
	if _, kept := screen.colours[first]; !kept {
		t.Fatal("the colours went with the picture")
	}
}

func TestArtworkThatNearlyFitsIsNotCopied(t *testing.T) {
	screen := newScreen(t)
	ready := art(408, 229, 20, 90, 200)
	page := browser.Page{Thumbnails: map[string]image.Image{"still": ready}}
	if screen.picture(page, "still", image.Pt(410, 230)) != ready {
		t.Fatal("a second copy was made")
	}
}

func TestEveryFailedShelfStaysVisible(t *testing.T) {
	for name, landing := range map[string]Landing{
		"first, next empty": {ResumeEnd: 5, NextEnd: 5, ResumeUnavailable: true},
		"last":              {ResumeEnd: 7, NextEnd: 9, LatestUnavailable: true},
	} {
		screen := newScreen(t)
		count := 4
		if name == "last" {
			count = 4
		}
		test := titles(5, count, Layout{Landing: &landing})
		frame := image.NewRGBA(display.Bounds())
		focus := len(test.page.Rows) - 1
		screen.Draw(frame, test.page, test.layout, focus)
		line := image.Rect(theme.Left, theme.FilmShelvesTop, theme.Right, theme.FilmShelvesTop+theme.FilmEmptyLine)
		found := false
		for y := line.Min.Y; y < line.Max.Y && !found; y++ {
			for x := line.Min.X; x < line.Max.X; x++ {
				if frame.RGBAAt(x, y) == theme.Pending {
					found = true
					break
				}
			}
		}
		if !found || !strings.Contains(failure(test.layout.failed()), "Could not load") {
			t.Fatalf("%s: no message on screen", name)
		}
		box := test.layout.landingBox(len(test.page.Rows), focus, screen.shown.top)
		if box.Max.Y > theme.FilmShelfBottom {
			t.Fatalf("%s: the selected card ends at %d", name, box.Max.Y)
		}
	}
}

func TestMoreMatchesAFullDraw(t *testing.T) {
	screen, full := newScreen(t), newScreen(t)
	test := titles(3, 3, Layout{})
	test.page.Rows = append(test.page.Rows, browser.Row{Title: "More"})
	for i, colour := range []uint8{230, 20, 120} {
		test.page.Rows[3+i].ArtKey = fmt.Sprint("more", i)
		test.page.Thumbnails[test.page.Rows[3+i].ArtKey] = art(222, 333, colour, 255-colour, 40)
	}
	frame, want := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	screen.Draw(frame, test.page, test.layout, 3)
	focus := 3
	for _, key := range []input.Kind{input.Right, input.Right, input.Left} {
		next := test.layout.Move(len(test.page.Rows), focus, key)
		screen.DrawFocus(frame, test.page, test.layout, focus, next)
		focus = next
		full.own = screen.own
		full.Draw(want, test.page, test.layout, focus)
		if string(frame.Pix) != string(want.Pix) {
			t.Fatalf("focus %d differs from a full draw", focus)
		}
	}
}

func BenchmarkScrollManyCovers(b *testing.B) {
	screen := newScreen(b)
	test := manyCovers(70)
	frame := image.NewRGBA(display.Bounds())
	focus := test.layout.Navigation
	screen.Draw(frame, test.page, test.layout, focus)
	b.ReportAllocs()
	step := theme.FilmPosterColumns
	for b.Loop() {
		next := focus + step
		if next >= len(test.page.Rows) || next < test.layout.Navigation {
			step, next = -step, focus-step
		}
		test.layout.GridFirst, _ = test.layout.Visible(len(test.page.Rows), focus)
		screen.DrawFocus(frame, test.page, test.layout, focus, next)
		focus = next
	}
}
