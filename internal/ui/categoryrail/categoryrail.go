// Package categoryrail draws the shared left navigation style of the settings.
package categoryrail

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// DrawItem draws one category or settings item in a rail.
func DrawItem(dst *image.RGBA, face *text.Fonts, box image.Rectangle, label string, active, focused bool) {
	fill, ink, border, edge := theme.SelectedSurface, theme.Text, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	if active {
		fill, ink = theme.Text, theme.Background
		if !focused {
			border = fill
		}
	}
	paint.Outlined(dst, box, theme.RowRadius, edge, border, fill)
	inner := box.Inset(theme.FilmTileInset * 2)
	mid := (box.Min.Y + box.Max.Y) / 2
	if active {
		x := inner.Max.X - 8
		paint.Stroke(dst, image.Pt(x-4, mid-6), image.Pt(x+2, mid), 2, ink)
		paint.Stroke(dst, image.Pt(x+2, mid), image.Pt(x-4, mid+6), 2, ink)
		inner.Max.X -= 24
	}
	if face.Width(theme.MinText, label) > inner.Dx() {
		runes := []rune(label)
		for len(runes) > 0 && face.Width(theme.MinText, string(runes)+"…") > inner.Dx() {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + "…"
	}
	face.Draw(dst, image.Pt(inner.Min.X, mid+theme.MinText/3), theme.MinText, ink, label)
}
