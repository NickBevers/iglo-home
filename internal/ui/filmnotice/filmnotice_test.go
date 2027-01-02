package filmnotice

import (
	"image"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/backdrop"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// OK does something on this page, so its button has to be there.
func TestButtonShowsAndTakesTheFocus(t *testing.T) {
	s, err := New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	dst := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
	state := State{Section: "Films and series", Title: "Films and series", Headline: "Could not load", Failed: true, Button: "Retry"}
	inside := image.Pt(theme.Left+theme.EventActionPad/2, theme.FilmNoticeButton+theme.EventActionHeight/2)
	focused := func() bool { return dst.RGBAAt(inside.X, inside.Y) == backdrop.Accent() }
	s.Draw(dst, state)
	if !focused() {
		t.Error("no focused button")
	}
	state.Header = true
	s.Draw(dst, state)
	idle := dst.RGBAAt(inside.X, inside.Y)
	if focused() {
		t.Error("the button keeps the focus under the header")
	}
	state.Button = ""
	s.Draw(dst, state)
	if dst.RGBAAt(inside.X, inside.Y) == idle {
		t.Error("the button without focus is missing")
	}
}
