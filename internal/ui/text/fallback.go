package text

import (
	_ "embed"
	"image"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Noto Sans CJK JP 2.004 covers Japanese, Korean and Chinese. It uses
// Japanese forms for shared ideographs and is licensed under OFL-NotoSansCJK.txt.
//
//go:embed NotoSansCJKjp-Regular.otf
var notoCJK []byte

var cjkFont = sync.OnceValue(func() *opentype.Font {
	f, err := opentype.Parse(notoCJK)
	if err != nil {
		panic(err)
	}
	return f
})

type fallbackFace struct {
	font.Face
	size int
	cjk  font.Face
}

func (f *fallbackFace) forRune(r rune) font.Face {
	if r <= unicode.MaxASCII {
		return f.Face
	}
	if _, ok := f.Face.GlyphAdvance(r); ok {
		return f.Face
	}
	if f.cjk == nil {
		f.cjk = sizedFace(cjkFont(), f.size)
	}
	if _, ok := f.cjk.GlyphAdvance(r); ok {
		return f.cjk
	}
	return f.Face
}

func (f *fallbackFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return f.forRune(r).Glyph(dot, r)
}

func (f *fallbackFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.forRune(r).GlyphBounds(r)
}

func (f *fallbackFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return f.forRune(r).GlyphAdvance(r)
}

func (f *fallbackFace) Kern(a, b rune) fixed.Int26_6 {
	face := f.forRune(a)
	if face == f.forRune(b) {
		return face.Kern(a, b)
	}
	return 0
}

func (f *fallbackFace) Close() error {
	if f.cjk != nil {
		// Both OpenType faces have a no-op Close.
		_ = f.cjk.Close()
	}
	return f.Face.Close()
}
