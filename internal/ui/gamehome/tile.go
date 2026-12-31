package gamehome

import (
	"image"
	"image/draw"
	"io"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// Tile is box art, ready to draw. It never changes.
type Tile struct {
	// Cover is what the start of the stream shows.
	Cover   *image.RGBA
	art     *image.RGBA // opaque, GameTileSize square
	palette theme.GamePalette
	tinted  bool // palette has the hues of the art
}

// NewTile decodes and scales, so it belongs beside the page and not in a key
// handler.
func NewTile(system string, data io.Reader) (*Tile, error) {
	source, err := artwork.Decode(data)
	if err != nil {
		return nil, err
	}
	t := &Tile{Cover: artwork.Contained(source, image.Pt(theme.GameCoverSize, theme.GameCoverSize))}
	art := artwork.Contained(source, image.Pt(theme.GameTileSize, theme.GameTileSize))
	t.art = image.NewRGBA(art.Rect)
	draw.Draw(t.art, art.Rect, image.NewUniform(theme.GameTileBack), image.Point{}, draw.Src)
	draw.Draw(t.art, art.Rect, art, image.Point{}, draw.Over)
	if hues, ok := artcolors.Of(source); ok {
		t.palette, t.tinted = artcolors.Recolor(gamescene.PlaceOf(system).Scene(), hues), true
	}
	return t, nil
}

// spans gives the rows of a rounded rectangle. A label only rounds its lower
// corners, so skip leaves rows out at the top.
func spans(area image.Rectangle, radius, skip int, paint func(y, from, to int)) {
	for row := skip; row < area.Dy(); row++ {
		away := max(radius-row, row-(area.Dy()-1-radius), 0) // from the straight part
		inset := 0
		for away > 0 && (radius-inset)*(radius-inset)+away*away > radius*radius {
			inset++
		}
		paint(area.Min.Y+row, area.Min.X+inset, area.Max.X-inset)
	}
}

func (t *Tile) draw(dst *image.RGBA, area image.Rectangle, bright bool) {
	spans(area, theme.GameTileRadius, 0, func(y, from, to int) {
		if y < dst.Rect.Min.Y || y >= dst.Rect.Max.Y {
			return
		}
		row := dst.Pix[dst.PixOffset(from, y):][:4*(to-from)]
		copy(row, t.art.Pix[t.art.PixOffset(from-area.Min.X, y-area.Min.Y):])
		if bright {
			return
		}
		for i := 0; i+3 < len(row); i += 4 {
			pixel := row[i : i+3 : i+3]
			pixel[0] = uint8(uint(pixel[0]) * theme.GameTileDim >> 8)
			pixel[1] = uint8(uint(pixel[1]) * theme.GameTileDim >> 8)
			pixel[2] = uint8(uint(pixel[2]) * theme.GameTileDim >> 8)
		}
	})
}
