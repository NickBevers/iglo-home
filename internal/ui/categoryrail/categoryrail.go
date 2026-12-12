// Package categoryrail draws the shared left navigation style and the Films and series rail.
package categoryrail

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

func Draw(dst *image.RGBA, fonts, bold *text.Fonts, rows []browser.Row, first, active, focus int) image.Rectangle {
	right := theme.Left + theme.FilmRailWidth
	divider := right + theme.FilmRailGap/2
	area := image.Rect(theme.Left, theme.FilmRailTop, divider+1, theme.FilmGridBottom)
	paint.Fill(dst, area, theme.Background)
	paint.Fill(dst, image.Rect(divider, area.Min.Y, divider+1, area.Max.Y), theme.DashboardBorder)

	search := len(rows) - 1
	box := image.Rect(theme.Left, area.Min.Y, right, area.Min.Y+theme.FilmRailSearchHeight)
	DrawItem(dst, bold, box, rows[search].Title, false, focus == search, true)
	for i := first; i < min(search, first+theme.FilmRailRows); i++ {
		y := theme.FilmRailCategoryTop + (i-first)*theme.FilmRailPitch
		box := image.Rect(theme.Left, y, right, y+theme.FilmRailRowHeight)
		face := fonts
		if i == active || i == focus {
			face = bold
		}
		DrawItem(dst, face, box, rows[i].Title, i == active, i == focus, false)
	}
	return area
}

func DrawItem(dst *image.RGBA, face *text.Fonts, box image.Rectangle, label string, active, focused, search bool) {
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
	if search {
		center := image.Pt(inner.Min.X+8, mid-3)
		paint.Outlined(dst, image.Rect(center.X-8, center.Y-8, center.X+8, center.Y+8), 8, 3, ink, fill)
		paint.Stroke(dst, center.Add(image.Pt(5, 5)), center.Add(image.Pt(13, 13)), 3, ink)
		inner.Min.X += 34
	}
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
