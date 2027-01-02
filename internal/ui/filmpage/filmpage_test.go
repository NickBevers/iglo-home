package filmpage

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

func poster(ink color.RGBA) image.Image {
	art := image.NewRGBA(image.Rect(0, 0, 60, 90))
	draw.Draw(art, art.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
	return art
}

// A fade that stops leaves a mix on the screen, so all of the page is due.
func TestShowAsksForAFullPaintWhenItCutsAFade(t *testing.T) {
	for name, calm := range map[string]bool{"setting off": false, "dark screen": true} {
		c, err := New(&gamescene.Stills{})
		if err != nil {
			t.Fatal(err)
		}
		blocked, now := false, time.Unix(1_700_000_000, 0)
		c.Calm = func() bool { return blocked }
		dst := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
		red, blue := poster(color.RGBA{R: 220, G: 60, A: 255}), poster(color.RGBA{G: 90, B: 220, A: 255})
		show := func(art image.Image, animated bool) bool {
			return c.Show(dst, "film", nil, art, theme.HintTop, nil, now, animated)
		}
		show(red, true)
		c.Paint(dst, dst.Rect)
		show(blue, true)
		if !c.Fading() {
			t.Fatalf("%s: late artwork does not fade", name)
		}
		c.Paint(dst, dst.Rect)
		blocked = calm
		if full := show(blue, calm); !full || c.Fading() {
			t.Errorf("%s: full paint %v, still fading %v", name, full, c.Fading())
		}
	}
}

// A fade cannot go on in another frame, so the page is due there.
func TestAdvanceAsksForAPageInAnotherFrame(t *testing.T) {
	c, err := New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	dst, other := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height)), image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
	backdrop := image.NewRGBA(image.Rect(0, 0, theme.Width, 800))
	draw.Draw(backdrop, backdrop.Rect, image.NewUniform(color.RGBA{B: 200, A: 255}), image.Point{}, draw.Src)
	art := poster(color.RGBA{R: 220, G: 60, A: 255})
	c.Show(dst, "film", nil, art, theme.HintTop, nil, now, true)
	c.Paint(dst, dst.Rect)
	c.Show(dst, "film", backdrop, art, theme.HintTop, nil, now, true)
	c.Paint(dst, dst.Rect)
	if _, page := c.Advance(other, now.Add(theme.GameChangeFrame)); !page || c.Fading() {
		t.Errorf("page %v, still fading %v", page, c.Fading())
	}
}
