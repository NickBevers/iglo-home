package tilerow

import (
	"image"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/scene"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Tile struct {
	Label string
	Icon  Icon
}

type Row []Tile

func (r Row) Draw(dst, backdrop *image.RGBA, fonts *text.Fonts, focus int) {
	for index := range r {
		r.drawTile(dst, backdrop, fonts, index, index == focus)
	}
}

// DrawFocus redraws only the two tiles whose focus changed.
func (r Row) DrawFocus(dst, backdrop *image.RGBA, fonts *text.Fonts, previous, next int) []image.Rectangle {
	if previous == next {
		return nil
	}
	var damage []image.Rectangle
	if previous >= 0 && previous < len(r) {
		damage = append(damage, r.drawTile(dst, backdrop, fonts, previous, false))
	}
	if next >= 0 && next < len(r) {
		damage = append(damage, r.drawTile(dst, backdrop, fonts, next, true))
	}
	return damage
}

func (r Row) drawTile(dst, backdrop *image.RGBA, fonts *text.Fonts, index int, focused bool) image.Rectangle {
	tile := r[index]
	available := theme.Width - 2*theme.SafeX - (len(r)-1)*theme.NavigationGap
	x := theme.SafeX + index*theme.NavigationGap + index*available/len(r)
	right := theme.SafeX + index*theme.NavigationGap + (index+1)*available/len(r)
	bounds := image.Rect(x, theme.NavigationY, right, theme.NavigationY+theme.NavigationHeight)
	prism := scene.Plaque(bounds, image.Pt(theme.Width/2, theme.Height/2), theme.PlaqueDepth)
	damage := prism.Bounds()
	draw.Draw(dst, damage, backdrop, damage.Min, draw.Src)

	face, edge, ink := theme.Navigation, theme.PanelEdge, theme.Text
	if focused {
		face, edge, ink = theme.Selected, theme.PanelLit, theme.SelectedInk
	}
	prism.Draw(dst, face, edge)

	labelWidth := fonts.Width(theme.TileLabelSize, tile.Label)
	contentWidth := theme.IconSize + theme.TileIconGap + labelWidth
	left := bounds.Min.X + (bounds.Dx()-contentWidth)/2
	centerY := bounds.Min.Y + bounds.Dy()/2
	icon := image.Rect(left, centerY-theme.IconSize/2, left+theme.IconSize, centerY+theme.IconSize/2)
	drawIcon(dst, icon, tile.Icon, ink)
	fonts.Draw(dst, image.Pt(icon.Max.X+theme.TileIconGap, centerY+theme.TileLabelSize/3), theme.TileLabelSize, ink, tile.Label)
	return damage
}
