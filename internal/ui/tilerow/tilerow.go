package tilerow

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Tile struct {
	Label string
	Icon  Icon
}

type Row []Tile

func (r Row) Draw(dst *image.RGBA, fonts *text.Fonts, focus int) {
	bounds := navigationBounds()
	paint.Rounded(dst, bounds, theme.NavigationRadius, theme.Border)
	paint.Rounded(dst, bounds.Inset(theme.NavigationBorder), theme.NavigationRadius-theme.NavigationBorder, theme.Navigation)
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
	row := navigationBounds().Inset(theme.NavigationInset)
	x := row.Min.X + index*row.Dx()/len(r)
	right := row.Min.X + (index+1)*row.Dx()/len(r)
	bounds := image.Rect(x, row.Min.Y, right, row.Max.Y)
	paint.Fill(dst, bounds, theme.Navigation)

	ink := theme.Text
	if focused {
		paint.Rounded(dst, bounds, theme.TileRadius, theme.Selected)
		ink = theme.SelectedInk
	}

	labelWidth := fonts.Width(theme.TileLabelSize, tile.Label)
	contentWidth := theme.IconSize + theme.TileIconGap + labelWidth
	left := bounds.Min.X + (bounds.Dx()-contentWidth)/2
	centerY := bounds.Min.Y + bounds.Dy()/2
	icon := image.Rect(left, centerY-theme.IconSize/2, left+theme.IconSize, centerY+theme.IconSize/2)
	drawIcon(dst, icon, tile.Icon, ink)
	fonts.Draw(dst, image.Pt(icon.Max.X+theme.TileIconGap, centerY+theme.TileLabelSize/3), theme.TileLabelSize, ink, tile.Label)
	return bounds
}

func navigationBounds() image.Rectangle {
	return image.Rect(theme.SafeX, theme.NavigationY, theme.Width-theme.SafeX, theme.NavigationY+theme.NavigationHeight)
}
