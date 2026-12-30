package filmgallery

import (
	"image"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

func TestConsoleFocusMovesWithThePhotoBackground(t *testing.T) {
	screen, err := New()
	if err != nil {
		t.Fatal(err)
	}
	layout := Layout{Cards: Consoles}
	page := browser.Page{Rows: []browser.Row{{ConsoleID: "gb"}, {ConsoleID: "gbc"}}}
	frame := image.NewRGBA(layout.scrollBounds())
	first := screen.drawCard(frame, page, layout, 0, 0, true)
	second := screen.drawCard(frame, page, layout, 1, 0, false)
	screen.DrawFocus(frame, page, layout, 0, 1)

	y := first.Min.Y + theme.GameConsoleInset + theme.GameConsolePhotoHeight/2
	for i, box := range []image.Rectangle{first, second} {
		fill, edge := theme.GameConsoleSurface, theme.GameConsoleSurface
		if i == 1 {
			fill, edge = theme.GameConsoleFocusSurface, theme.Focus
		}
		if frame.RGBAAt(box.Min.X, y) != edge || frame.RGBAAt(box.Min.X+2*theme.GameConsoleInset, y) != fill {
			t.Errorf("card %d has the wrong focus ring or photo background", i)
		}
	}
}
