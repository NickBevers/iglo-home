// Package sidebar draws the shared style of left navigation for Settings.
package sidebar

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/categoryrail"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Screen struct {
	regular, bold *text.Fonts
}

func New(regular, bold *text.Fonts) Screen {
	return Screen{regular: regular, bold: bold}
}

func (s Screen) Draw(dst *image.RGBA, labels []string, active, focus int) image.Rectangle {
	right := theme.Left + theme.FilmRailWidth
	divider := right + theme.FilmRailGap/2
	area := image.Rect(theme.Left, theme.SettingsRailContentY, divider+1, theme.Bottom)
	paint.Fill(dst, area, theme.Background)
	paint.Fill(dst, image.Rect(divider, area.Min.Y, divider+1, area.Max.Y), theme.DashboardBorder)
	for i, label := range labels {
		y := area.Min.Y + i*theme.FilmRailPitch
		box := image.Rect(area.Min.X, y, right, y+theme.FilmRailRowHeight)
		font := s.regular
		if i == active || i == focus {
			font = s.bold
		}
		categoryrail.DrawItem(dst, font, box, label, i == active, i == focus, false)
	}
	return area
}
