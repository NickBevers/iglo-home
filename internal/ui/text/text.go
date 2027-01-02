// Package text draws the bundled fonts used by Iglo Home.
package text

import (
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"sort"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Atkinson Hyperlegible is distributed under the license in OFL.txt.
//
//go:embed AtkinsonHyperlegible-Regular.ttf
var atkinson []byte

//go:embed AtkinsonHyperlegible-Bold.ttf
var atkinsonBold []byte

// Fonts is a collection of faces and their glyphs for one drawing loop.
type Fonts struct {
	base  *opentype.Font
	faces map[int]font.Face
}

func New() (*Fonts, error) {
	return newFonts(atkinson)
}

func NewBold() (*Fonts, error) {
	return newFonts(atkinsonBold)
}

func newFonts(data []byte) (*Fonts, error) {
	base, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return &Fonts{base: base, faces: make(map[int]font.Face)}, nil
}

func (f *Fonts) face(size int) font.Face {
	if face, ok := f.faces[size]; ok {
		return face
	}
	face := &fallbackFace{Face: sizedFace(f.base, size), size: size}
	f.faces[size] = &cachedFace{Face: face, glyphs: make(map[glyphKey]glyph)}
	return f.faces[size]
}

func sizedFace(base *opentype.Font, size int) font.Face {
	face, err := opentype.NewFace(base, &opentype.FaceOptions{
		Size: float64(size), DPI: 72, Hinting: font.HintingNone,
	})
	if err != nil {
		// The bundled font was parsed and the theme sets the supported sizes.
		panic(err)
	}
	return face
}

func (f *Fonts) Width(size int, label string) int {
	return font.MeasureString(f.face(size), label).Ceil()
}

// Reach is how far label paints to the right. The last letter can go past the
// width.
func (f *Fonts) Reach(size int, label string) int {
	bounds, advance := font.BoundString(f.face(size), label)
	return max(advance, bounds.Max.X).Ceil()
}

// CenteredBaseline places the visible glyph bounds around the given center.
func (f *Fonts) CenteredBaseline(size, center int, label string) int {
	bounds, _ := font.BoundString(f.face(size), label)
	return center - (bounds.Min.Y+bounds.Max.Y).Round()/2
}

// Wrap breaks label into lines no wider than width, at spaces. A word wider
// than width keeps its own line.
func (f *Fonts) Wrap(size, width int, label string) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(label) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if line != "" && f.Width(size, next) > width {
			lines = append(lines, line)
			next = word
		}
		line = next
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// fitLimit is more characters than any line shows. A much longer label would
// overflow the fixed point width.
const fitLimit = 1024

// Fit shortens label with an ellipsis until it is no wider than width.
func (f *Fonts) Fit(size, width int, label string) string {
	characters := make([]rune, 0, min(len(label), fitLimit))
	whole := true
	for _, r := range label {
		if len(characters) == fitLimit {
			whole = false
			break
		}
		characters = append(characters, r)
	}
	if whole && f.Width(size, label) <= width {
		return label
	}
	kept := sort.Search(len(characters), func(n int) bool {
		return f.Width(size, string(characters[:n+1])+"…") > width
	})
	return string(characters[:kept]) + "…"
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
	// Quarter pixel steps look the same from the sofa and keep a paragraph
	// within the cache, where 1/64 steps would clear it on every screen.
	const quarter = fixed.Int26_6(16)
	fraction := dot.Sub(fixed.P(origin.X, origin.Y))
	key := glyphKey{char: char, dot: fixed.Point26_6{X: fraction.X / quarter * quarter, Y: fraction.Y / quarter * quarter}}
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
