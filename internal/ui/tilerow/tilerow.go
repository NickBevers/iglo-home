package tilerow

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Tile struct {
	Label         string
	Icon          Icon
	Accent        color.RGBA
	AccentSurface color.RGBA
}

type Row []Tile

func (r Row) Draw(dst *image.RGBA, fonts *text.Fonts, focus int) {
	for index := range r {
		r.drawTile(dst, fonts, index, index == focus)
	}
}

// DrawFocus redraws only the two tiles whose focus changed.
func (r Row) DrawFocus(dst *image.RGBA, fonts *text.Fonts, previous, next int) []image.Rectangle {
	if previous == next {
		return nil
	}
	var damage []image.Rectangle
	if previous >= 0 && previous < len(r) {
		damage = append(damage, r.drawTile(dst, fonts, previous, false))
	}
	if next >= 0 && next < len(r) {
		damage = append(damage, r.drawTile(dst, fonts, next, true))
	}
	return damage
}

func (r Row) drawTile(dst *image.RGBA, fonts *text.Fonts, index int, focused bool) image.Rectangle {
	tile := r[index]
	focusMargin := theme.FocusGap + theme.FocusWidth
	available := theme.Width - 2*(theme.SafeX+focusMargin) - (len(r)-1)*theme.TileGap
	width := available / len(r)
	x := theme.SafeX + focusMargin + index*(width+theme.TileGap)
	bounds := image.Rect(x, theme.TileY, x+width, theme.TileY+theme.TileHeight)
	damage := bounds.Inset(-focusMargin)
	paint.Fill(dst, damage, theme.Background)

	fill := theme.Surface
	if focused {
		paint.Rounded(dst, damage, theme.TileRadius+focusMargin, theme.Focus)
		paint.Rounded(dst, damage.Inset(theme.FocusWidth), theme.TileRadius+theme.FocusGap, theme.Background)
		fill = theme.FocusSurface
	}
	paint.Rounded(dst, bounds, theme.TileRadius, fill)

	accentMin := bounds.Min.Add(image.Pt(theme.TilePadding, theme.TileIconOffset))
	accent := image.Rectangle{Min: accentMin, Max: accentMin.Add(image.Pt(theme.TileAccent, theme.TileAccent))}
	paint.Rounded(dst, accent, theme.TileRadius, tile.AccentSurface)
	drawIcon(dst, accent, tile.Icon, tile.Accent)
	fonts.Draw(dst, image.Pt(bounds.Min.X+theme.TilePadding, bounds.Max.Y-theme.TileLabelLift), theme.BodySize, theme.Text, tile.Label)
	return damage
}
