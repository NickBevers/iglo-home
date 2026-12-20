// Package brightness draws the OLED pixel brightness slider.
package brightness

import (
	"fmt"
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Screen struct {
	regular, bold *text.Fonts
}

func New(regular, bold *text.Fonts) Screen {
	return Screen{regular: regular, bold: bold}
}

func (s Screen) Draw(dst *image.RGBA, value int, focused bool) {
	x, y := theme.FilmRailContentLeft, theme.SettingsRailContentY
	box := image.Rect(x, y, theme.Right, y+theme.SettingsToggleRow)
	fill, border, edge := theme.SettingsPanel, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.SettingsRadius, edge, border, fill)
	content := box.Inset(theme.SettingsRowPad)
	baseline := s.bold.CenteredBaseline(theme.SettingsLabelText, content.Min.Y+content.Dy()/2, "OLED Pixel Brightness")
	s.bold.Draw(dst, image.Pt(content.Min.X, baseline), theme.SettingsLabelText, theme.Text, "OLED Pixel Brightness")
	level := fmt.Sprintf("‹  %d  ›", value)
	width := s.bold.Width(theme.SettingsLabelText, level)
	s.bold.Draw(dst, image.Pt(content.Max.X-width, baseline), theme.SettingsLabelText, theme.Focus, level)

	y = box.Max.Y + theme.SettingsBrightnessTrackPadding
	track := image.Rect(x+theme.SettingsRowPad, y, theme.Right-theme.SettingsRowPad, y+theme.SettingsBrightnessTrackHeight)
	paint.Rounded(dst, track, track.Dy()/2, theme.DashboardBorder)
	if value > 0 {
		filled := track
		filled.Max.X = filled.Min.X + track.Dx()*value/100
		paint.Rounded(dst, filled, filled.Dy()/2, theme.Focus)
	}
	y = track.Max.Y + theme.SettingsSectionHeight
	s.regular.Draw(dst, image.Pt(x, y), theme.SettingsBodyText, theme.Secondary, "Left or Right changes brightness · OK or Back closes")
	y += theme.SettingsSectionHeight
	s.regular.Draw(dst, image.Pt(x, y), theme.SettingsBodyText, theme.Secondary, "Iglo Home remembers the last level it applied.")
}
