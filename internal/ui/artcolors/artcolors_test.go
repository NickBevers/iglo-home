package artcolors

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func art(inks ...color.Color) *image.RGBA {
	m := image.NewRGBA(image.Rect(10, 20, 610, 620))
	for i, ink := range inks {
		draw.Draw(m, image.Rect(10, 20+i*600/len(inks), 610, 620), image.NewUniform(ink), image.Point{}, draw.Src)
	}
	return m
}

func apart(a, b float64) float64 { return math.Abs(math.Remainder(a-b, 2*math.Pi)) }

func TestArtWithoutColourKeepsTheConsole(t *testing.T) {
	for name, m := range map[string]image.Image{
		"missing": nil, "empty": image.NewRGBA(image.Rectangle{}), "clear": image.NewRGBA(image.Rect(0, 0, 9, 9)),
		"black": art(color.Black), "white": art(color.White), "grey": art(color.Gray{90}, color.Gray{160}), "faded": art(color.RGBA{130, 126, 124, 255}),
	} {
		if hues, ok := Of(m); ok {
			t.Errorf("%s art gives %v", name, hues)
		}
	}
}

func TestLeadingHues(t *testing.T) {
	red, blue := color.RGBA{200, 40, 40, 255}, color.RGBA{40, 80, 200, 255}
	hue := func(c color.RGBA) float64 { _, _, h := lchOf(color.NRGBA(c)); return h }
	got, ok := Of(art(blue, blue, red))
	if !ok || apart(got.Main, hue(blue)) > .05 || apart(got.Second, hue(red)) > .05 {
		t.Errorf("got %v, want %.2f and %.2f", got, hue(blue), hue(red))
	}
	if again, _ := Of(art(blue, blue, red)); again != got {
		t.Error("the same art gives other hues")
	}
	if one, ok := Of(art(red)); !ok || apart(one.Main, hue(red)) > .05 || apart(one.Second, one.Main) > .51 {
		t.Errorf("one colour gives %v", one)
	}
	if tiny, ok := Of(art(red).SubImage(image.Rect(10, 20, 11, 21))); !ok || apart(tiny.Main, hue(red)) > .05 {
		t.Error("one pixel gives", tiny, ok)
	}
}

func TestSamplingTakesNoMemory(t *testing.T) {
	m := art(color.RGBA{200, 40, 40, 255})
	photo := image.NewYCbCr(m.Rect, image.YCbCrSubsampleRatio420)
	flat := image.NewPaletted(m.Rect, color.Palette{color.NRGBA{200, 40, 40, 255}})
	for name, m := range map[string]image.Image{"RGBA": m, "YCbCr": photo, "paletted": flat} {
		if n := testing.AllocsPerRun(5, func() { Of(m) }); n > 0 {
			t.Errorf("%s: %v allocations", name, n)
		}
	}
	type plain struct{ image.Image } // an image without the fast way in
	fast, _ := Of(m)
	if slow, ok := Of(plain{m}); !ok || slow != fast {
		t.Error("the two ways to read a pixel differ")
	}
}

func TestRecolorKeepsLightness(t *testing.T) {
	for n, scene := range []theme.GameScene{theme.GameWindmill, theme.GameCanyon, theme.GameWaterfall, theme.GamePeaks, theme.GameHarbour, theme.GameBridge, theme.GameTerraces, theme.GameSkyline, theme.GameLanterns, theme.GameTheatre, theme.GameIgloo} {
		for i := range 36 {
			h := float64(i) * math.Pi / 18
			for slot, ink := range Recolor(scene, Hues{Main: h, Second: h + 2}) {
				old := scene.Inks[slot]
				if old.A == 0 {
					if ink != old {
						t.Fatalf("scene %d fills slot %d", n, slot)
					}
					continue
				}
				l, c, _ := lchOf(ink)
				want, _, _ := lchOf(old)
				if slot == theme.GameAccent {
					want = theme.GameArtAccent
				}
				if math.Abs(l-want) > .012 || c > theme.GameArtChroma+.01 || ink.A != 255 {
					t.Errorf("scene %d slot %d in hue %d: lightness %.3f for %.3f, chroma %.3f", n, slot, i, l, want, c)
				}
			}
		}
	}
}

func BenchmarkOf(b *testing.B) {
	m := art(color.RGBA{200, 40, 40, 255}, color.RGBA{40, 80, 200, 255}, color.RGBA{40, 160, 90, 255})
	for b.Loop() {
		Of(m)
	}
}

func BenchmarkRecolor(b *testing.B) {
	for b.Loop() {
		Recolor(theme.GameHarbour, Hues{Main: 1, Second: 4})
	}
}
