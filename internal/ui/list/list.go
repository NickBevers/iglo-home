package list

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// Draw displays the visible rows in bounds. Focus is relative to rows.
func Draw(dst *image.RGBA, fonts *text.Fonts, bounds image.Rectangle, rows []string, focus int) {
	dst = dst.SubImage(bounds).(*image.RGBA)
	y := bounds.Min.Y
	for index, label := range rows {
		if y+theme.ListRowHeight > bounds.Max.Y {
			break
		}
		if index == focus {
			row := image.Rect(bounds.Min.X, y, bounds.Max.X, y+theme.ListRowHeight)
			paint.Rounded(dst, row, theme.ListRowRadius, theme.FocusSurface)
			paint.Fill(dst, image.Rect(row.Min.X, row.Min.Y+theme.ListRowRadius, row.Min.X+theme.ListFocusWidth, row.Max.Y-theme.ListRowRadius), theme.Focus)
		}
		baseline := y + (theme.ListRowHeight+theme.BodySize)/2
		fonts.Draw(dst, image.Pt(bounds.Min.X+theme.ListRowPadding, baseline), theme.BodySize, theme.Text, label)
		y += theme.ListRowHeight
	}
}
