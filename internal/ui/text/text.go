// Package text draws the bundled Atkinson Hyperlegible font.
package text

import (
	_ "embed"
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Atkinson Hyperlegible is distributed under the license in OFL.txt.
//
//go:embed AtkinsonHyperlegible-Regular.ttf
var atkinson []byte

// Fonts is a collection of faces and their glyphs for one drawing loop.
type Fonts struct {
	base  *opentype.Font
	faces map[int]font.Face
}

func New() (*Fonts, error) {
	base, err := opentype.Parse(atkinson)
	if err != nil {
		return nil, err
	}
	return &Fonts{base: base, faces: make(map[int]font.Face)}, nil
}

func (f *Fonts) face(size int) font.Face {
	if face, ok := f.faces[size]; ok {
		return face
	}
	face, err := opentype.NewFace(f.base, &opentype.FaceOptions{
		Size: float64(size), DPI: 72, Hinting: font.HintingNone,
	})
	if err != nil {
		// The bundled font was parsed and the theme sets the supported sizes.
		panic(err)
	}
	f.faces[size] = &cachedFace{Face: face, glyphs: make(map[glyphKey]glyph)}
	return f.faces[size]
}

func (f *Fonts) Width(size int, label string) int {
	return font.MeasureString(f.face(size), label).Ceil()
}

func (f *Fonts) Draw(dst *image.RGBA, baseline image.Point, size int, ink color.RGBA, label string) {
	d := font.Drawer{Dst: dst, Src: image.NewUniform(ink), Face: f.face(size), Dot: fixed.P(baseline.X, baseline.Y)}
	d.DrawString(label)
}

type glyphKey struct {
	char rune
	dot  fixed.Point26_6
}

type glyph struct {
	rect    image.Rectangle
	mask    *image.Alpha
	advance fixed.Int26_6
}

type cachedFace struct {
	font.Face
	glyphs map[glyphKey]glyph
}

func (f *cachedFace) Glyph(dot fixed.Point26_6, char rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	origin := image.Pt(dot.X.Floor(), dot.Y.Floor())
	key := glyphKey{char: char, dot: dot.Sub(fixed.P(origin.X, origin.Y))}
	g, ok := f.glyphs[key]
	if !ok {
		rect, mask, offset, advance, found := f.Face.Glyph(key.dot, char)
		if !found {
			return rect.Add(origin), mask, offset, advance, false
		}
		// A face can reuse and overwrite the alpha mask for its next glyph.
		copy := image.NewAlpha(image.Rectangle{Max: rect.Size()})
		if mask != nil {
			draw.Draw(copy, copy.Bounds(), mask, offset, draw.Src)
		}
		g = glyph{rect: rect, mask: copy, advance: advance}
		const glyphLimit = 384
		if len(f.glyphs) == glyphLimit {
			clear(f.glyphs)
		}
		f.glyphs[key] = g
	}
	return g.rect.Add(origin), g.mask, image.Point{}, g.advance, true
}
