// Package settingsgear draws the section shortcut to TV Settings.
package settingsgear

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func Bounds() image.Rectangle {
	top := theme.SectionHeaderCenterY - theme.SettingsGearSize/2
	return image.Rect(theme.SectionHeaderRight+theme.SettingsGearGap, top, theme.Right, top+theme.SettingsGearSize)
}

func Draw(dst *image.RGBA, icons *brandicon.Set, focused bool) image.Rectangle {
	box := Bounds()
	fill, border, edge := theme.SelectedSurface, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.SettingsTabRadius, edge, border, fill)
	icons.Draw(dst, box.Inset(theme.SettingsGearInset), brandicon.Settings)
	return box
}
