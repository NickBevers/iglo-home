package filmgallery

import (
	"image"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func TestCategoryContentsDoNotTouchTheClock(t *testing.T) {
	screen, err := New()
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(display.Bounds())
	clock := image.Rect(theme.Right-theme.ClockWidth, theme.SafeY, theme.Right, theme.HeaderBaseline+theme.HeaderSpacing)
	paint.Fill(frame, clock, theme.Focus)
	page := browser.Page{Section: "Films and series", Title: "Next up", Rows: []browser.Row{
		{Title: "Continue watching"}, {Title: "Next up"}, {Title: "Search"}, {Title: "Pilot"},
	}}
	layout := Layout{Navigation: 3, Active: 1, Cards: Rows}
	for _, damage := range screen.DrawContents(frame, page, layout, 1) {
		if damage.Overlaps(clock) {
			t.Fatalf("category change includes clock in damage %v", damage)
		}
	}
	for y := clock.Min.Y; y < clock.Max.Y; y++ {
		for x := clock.Min.X; x < clock.Max.X; x++ {
			if frame.RGBAAt(x, y) != theme.Focus {
				t.Fatalf("clock area changed at %d, %d", x, y)
			}
		}
	}
}

func TestActiveRailItemRetainsItsBackgroundWhenFocused(t *testing.T) {
	screen, err := New()
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(display.Bounds())
	layout := Layout{Navigation: 3, Active: 0, SideRail: true}
	page := browser.Page{Rows: []browser.Row{{Title: "Anime"}, {Title: "Movies"}, {Title: "Search"}}}
	for _, focus := range []int{0, 1} {
		screen.drawNav(frame, page, layout, focus)
		y := theme.FilmRailCategoryTop + theme.FilmRailRowHeight/2
		if got := frame.RGBAAt(theme.Left+theme.FilmRailWidth/2, y); got != theme.Text {
			t.Fatalf("focus %d changed the active fill to %v", focus, got)
		}
		if focus == 0 && frame.RGBAAt(theme.Left+1, y) != theme.Focus {
			t.Fatal("focused active category needs a focus ring")
		}
	}
}
