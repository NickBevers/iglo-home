// Package menu draws the home destinations as a single navigation list.
package menu

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type List []string

func (m List) Draw(dst *image.RGBA, fonts *text.Fonts, focus int) {
	for index := range m {
		m.drawRow(dst, fonts, index, index == focus)
	}
}

// DrawFocus redraws the two rows affected by a focus move.
func (m List) DrawFocus(dst *image.RGBA, fonts *text.Fonts, previous, next int) []image.Rectangle {
	if previous == next {
		return nil
	}
	var damage []image.Rectangle
	if previous >= 0 && previous < len(m) {
		damage = append(damage, m.drawRow(dst, fonts, previous, false))
	}
	if next >= 0 && next < len(m) {
		damage = append(damage, m.drawRow(dst, fonts, next, true))
	}
	return damage
}

func (m List) drawRow(dst *image.RGBA, fonts *text.Fonts, index int, focused bool) image.Rectangle {
	y := theme.MenuY + index*theme.MenuRowHeight
	row := image.Rect(theme.ColumnLeft, y, theme.ColumnRight, y+theme.MenuRowHeight)
	paint.Fill(dst, row, theme.Background)

	ink := theme.Secondary
	if focused {
		paint.Rounded(dst, row, theme.MenuRadius, theme.FocusSurface)
		top := row.Min.Y + (row.Dy()-theme.MenuMarkerHeight)/2
		marker := image.Rect(row.Min.X, top, row.Min.X+theme.MenuMarkerWidth, top+theme.MenuMarkerHeight)
		paint.Rounded(dst, marker, theme.MenuMarkerWidth/2, theme.Focus)
		ink = theme.Text
	} else if index < len(m)-1 {
		divider := image.Rect(row.Min.X+theme.MenuPadding, row.Max.Y-theme.MenuDivider,
			row.Max.X-theme.MenuPadding, row.Max.Y)
		paint.Fill(dst, divider, theme.Divider)
	}

	baseline := y + row.Dy()/2 + theme.MenuLabelSize/3
	fonts.Draw(dst, image.Pt(row.Min.X+theme.MenuPadding, baseline), theme.MenuLabelSize, ink, m[index])
	return row
}
