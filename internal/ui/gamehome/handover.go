package gamehome

import (
	"image"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// What the page of a game takes over from the page that it opens from.

// Stage lends the scene that is on screen to the page of a game.
func (s *Screen) Stage() *gamescene.Stage {
	s.lent = true
	return s.stage
}

// Tint gives a look the colours of the box art.
func (t *Tile) Tint(look gamescene.Look) gamescene.Look {
	if t.tinted {
		look.Palette = t.palette
	}
	return look
}

// TintOf is Tint without the work of a tile, for box art that is only scaled.
func TintOf(system string, cover image.Image, look gamescene.Look) gamescene.Look {
	if hues, ok := artcolors.Of(bare(cover)); ok {
		look.Palette = artcolors.Recolor(gamescene.PlaceOf(system).Scene(), hues)
	}
	return look
}

// CoverTile makes a tile from a cover that another page scaled. It gives the
// colours of TintOf. It belongs beside the page.
func CoverTile(system string, cover image.Image) *Tile {
	source := bare(cover)
	t := &Tile{Cover: artwork.Contained(source, image.Pt(theme.GameCoverSize, theme.GameCoverSize))}
	art := artwork.Contained(source, image.Pt(theme.GameTileSize, theme.GameTileSize))
	t.art = image.NewRGBA(art.Rect)
	draw.Draw(t.art, art.Rect, image.NewUniform(theme.GameTileBack), image.Point{}, draw.Src)
	draw.Draw(t.art, art.Rect, art, image.Point{}, draw.Over)
	if hues, ok := artcolors.Of(source); ok {
		t.palette, t.tinted = artcolors.Recolor(gamescene.PlaceOf(system).Scene(), hues), true
	}
	return t
}

// bare cuts off the empty bars around a cover that keeps its shape.
func bare(cover image.Image) image.Image {
	area := cover.Bounds()
	part, ok := cover.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok || area.Empty() {
		return cover
	}
	middle := area.Min.Add(area.Size().Div(2))
	clear := func(x, y int) bool { _, _, _, a := cover.At(x, y).RGBA(); return a < 0x8000 }
	if clear(middle.X, middle.Y) {
		return cover
	}
	for clear(area.Min.X, middle.Y) {
		area.Min.X++
	}
	for clear(area.Max.X-1, middle.Y) {
		area.Max.X--
	}
	for clear(middle.X, area.Min.Y) {
		area.Min.Y++
	}
	for clear(middle.X, area.Max.Y-1) {
		area.Max.Y--
	}
	return part.SubImage(area)
}

// Front is box art in its own shape, without the bars that make it a square.
type Front struct {
	art  *image.RGBA
	area image.Rectangle // of the art
}

func (t *Tile) Front() *Front {
	f := &Front{art: t.art, area: t.art.Rect}
	if cover := t.Cover.Rect; !cover.Empty() {
		part, side := bare(t.Cover).Bounds(), t.art.Rect.Dx()
		// Rounded inward, so that no bar shows.
		f.area.Min = image.Pt((part.Min.X*side+cover.Dx()-1)/cover.Dx(), (part.Min.Y*side+cover.Dy()-1)/cover.Dy())
		f.area.Max = image.Pt(part.Max.X*side/cover.Dx(), part.Max.Y*side/cover.Dy())
		// Very narrow art would vanish. Its middle is that of the tile.
		if f.area.Dx() < 1 {
			f.area.Min.X, f.area.Max.X = (side-1)/2, (side+1)/2
		}
		if f.area.Dy() < 1 {
			f.area.Min.Y, f.area.Max.Y = (side-1)/2, (side+1)/2
		}
	}
	return f
}

func (f *Front) Size() image.Point { return f.area.Size() }

// Draw puts it on the page with rounded corners.
func (f *Front) Draw(dst *image.RGBA, at image.Point) {
	place := image.Rectangle{Min: at, Max: at.Add(f.area.Size())}
	paint.Spans(place, min(theme.GamePageArtRadius, place.Dx()/2, place.Dy()/2), 0, func(y, from, to int) {
		copy(dst.Pix[dst.PixOffset(from, y):][:4*(to-from)], f.art.Pix[f.art.PixOffset(f.area.Min.X+from-at.X, f.area.Min.Y+y-at.Y):])
	})
}
