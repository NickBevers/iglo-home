package gamehome

import (
	"image"
	"image/draw"
	"io"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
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

func (t *Tile) draw(dst *image.RGBA, area image.Rectangle, bright bool) {
	hero.Picture(dst, area, t.art, bright)
}
