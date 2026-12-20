package text

import (
	"image"
	"image/color"
	"testing"
	"unicode"

	"golang.org/x/image/math/fixed"
)

func TestCJKTrackMetadata(t *testing.T) {
	for name, newFonts := range map[string]func() (*Fonts, error){"regular": New, "bold": NewBold} {
		t.Run(name, func(t *testing.T) {
			fonts, err := newFonts()
			if err != nil {
				t.Fatal(err)
			}
			const size = 40
			face := fonts.face(size).(*cachedFace).Face.(*fallbackFace)
			if face.forRune('A') != face.Face || face.cjk != nil {
				t.Fatal("Latin text should use Atkinson without loading the fallback")
			}
			for _, label := range []string{
				"ゆある『アスノヨゾラ哨戒班』- 歌ってみた【MV】",
				"한국 음악",
				"简体中文 · 繁體中文",
			} {
				for _, r := range label {
					if !unicode.Is(unicode.Han, r) && !unicode.Is(unicode.Hangul, r) &&
						!unicode.Is(unicode.Hiragana, r) && !unicode.Is(unicode.Katakana, r) {
						continue
					}
					rect, mask, _, advance, found := fonts.face(size).Glyph(fixed.P(0, size), r)
					if !found || advance <= 0 || rect.Empty() || mask == nil {
						t.Errorf("missing glyph for %q in %q", r, label)
					}
				}
				width := fonts.Width(size, label)
				frame := image.NewRGBA(image.Rect(0, 0, width+2*size, 2*size))
				fonts.Draw(frame, image.Pt(size, fonts.CenteredBaseline(size, size, label)), size, color.RGBA{R: 255, G: 255, B: 255, A: 255}, label)
				visible := 0
				for y := 0; y < frame.Bounds().Dy(); y++ {
					for x := 0; x < frame.Bounds().Dx(); x++ {
						if frame.RGBAAt(x, y).A != 0 {
							visible++
						}
					}
				}
				if visible == 0 {
					t.Errorf("nothing was drawn for %q", label)
				}
			}
		})
	}
}
