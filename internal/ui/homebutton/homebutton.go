// Package homebutton draws the shortcut to the TV dashboard.
package homebutton

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func Bounds() image.Rectangle {
	top := theme.SectionHeaderCenterY - theme.SettingsGearSize/2
	return image.Rect(theme.SectionHomeLeft, top, theme.SectionHomeRight, top+theme.SettingsGearSize)
}

func QueueBounds() image.Rectangle {
	top := theme.MusicQueueHeaderTop + (theme.MusicQueueControl-theme.SettingsGearSize)/2
	return image.Rect(theme.Right-theme.SettingsGearSize, top, theme.Right, top+theme.SettingsGearSize)
}

func Draw(dst *image.RGBA, icons *brandicon.Set, box image.Rectangle, focused bool) image.Rectangle {
	fill, border, edge := theme.SelectedSurface, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.SettingsTabRadius, edge, border, fill)
	icons.Draw(dst, box.Inset(theme.SettingsGearInset), brandicon.Home)
	return box
}
