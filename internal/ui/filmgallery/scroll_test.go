package filmgallery

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestScrollClipsAndSettlesOnTheNewViewport(t *testing.T) {
	area := (Layout{}).scrollBounds()
	frame := image.NewRGBA(area.Inset(-1))
	before := color.RGBA{R: 220, A: 255}
	after := color.RGBA{B: 220, A: 255}
	now := time.Unix(1, 0)
	for _, delta := range []int{-200, 200} {
		var scroll Scroll
		draw.Draw(frame, area, image.NewUniform(before), image.Point{}, draw.Src)
		scroll.CaptureBefore(frame, area)
		draw.Draw(frame, area, image.NewUniform(after), image.Point{}, draw.Src)
		scroll.Start(frame, image.Pt(0, delta), now)
		damage, more := scroll.Frame(frame, now.Add(theme.FilmScrollDuration/2))
		if !more || damage != area {
			t.Fatalf("middle of scroll: damage %v, more %v", damage, more)
		}
		top, bottom := frame.RGBAAt(area.Min.X, area.Min.Y), frame.RGBAAt(area.Min.X, area.Max.Y-1)
		wantTop, wantBottom := before, after
		if delta < 0 {
			wantTop, wantBottom = after, before
		}
		if top != wantTop || bottom != wantBottom {
			t.Fatalf("scroll %d mixed the viewports in the wrong order: %v and %v", delta, top, bottom)
		}
		_, more = scroll.Frame(frame, now.Add(theme.FilmScrollDuration))
		if more || frame.RGBAAt(area.Min.X, area.Min.Y) != after || frame.RGBAAt(area.Min.X, area.Max.Y-1) != after {
			t.Fatal("scroll did not settle on the destination")
		}
		if frame.RGBAAt(area.Min.X-1, area.Min.Y).A != 0 {
			t.Fatal("scroll wrote outside the viewport")
		}
	}
}
