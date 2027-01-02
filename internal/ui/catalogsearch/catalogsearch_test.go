package catalogsearch

import (
	"image"
	"slices"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

func TestLongHeadingLeavesNothingBehind(t *testing.T) {
	screen, err := New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	rows := []browser.Row{{Title: "One", Meta: "Star Trek: The Next Generation, season 7, episode 25: All Good Things"}, {Title: "Two", Meta: "Film"}}
	view := View{Query: "star", Count: 2, Key: -1, Rows: rows, Layout: NewLayout([]Group{{Title: "Episodes", Compact: true, Count: 2}})}
	frame, whole := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	screen.Draw(frame, view)
	view.Focus, view.Selected = 1, 1
	screen.DrawInput(frame, -1, view, false)
	screen.Draw(whole, view)
	area := metaArea()
	area.Max.X = display.Bounds().Max.X
	for y := area.Min.Y; y < area.Max.Y; y++ {
		a, b := frame.PixOffset(area.Min.X, y), frame.PixOffset(area.Max.X, y)
		if !slices.Equal(frame.Pix[a:b], whole.Pix[a:b]) {
			t.Fatalf("line %d differs", y)
		}
	}
}
