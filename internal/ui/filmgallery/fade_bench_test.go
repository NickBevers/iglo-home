package filmgallery

import (
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// BenchmarkFadeFrame is one frame between two titles of a film library.
func BenchmarkFadeFrame(b *testing.B) {
	screen := newScreen(b)
	screen.Animated = func() bool { return true }
	now := at
	screen.Clock = func() time.Time { return now }
	test := titles(3, 30, Layout{})
	first := test.layout.Navigation
	test.page.Thumbnails["art0"] = art(222, 333, 190, 60, 30)
	test.page.Thumbnails["art1"] = art(222, 333, 30, 90, 200)
	frame, shown := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	focus := first
	screen.Draw(frame, test.page, test.layout, focus)
	change := func() {
		previous := focus
		focus = 2*first + 1 - focus
		screen.DrawFocus(frame, test.page, test.layout, previous, focus)
		for page := false; !page; {
			now = now.Add(theme.GameChangeFrame)
			_, page = screen.Advance(frame, now)
			screen.scene.Stage.Stills.Get(screen.scene.Wanted())
		}
		screen.Draw(frame, test.page, test.layout, focus)
		screen.Advance(frame, now)
	}
	change()
	b.ReportAllocs()
	for b.Loop() {
		if !screen.scene.Stage.Changing() {
			b.StopTimer()
			change()
			b.StartTimer()
		}
		now = now.Add(theme.GameChangeFrame)
		regions, _ := screen.Advance(frame, now)
		for _, area := range regions {
			draw.Draw(shown, area, frame, area.Min, draw.Src)
		}
	}
}
