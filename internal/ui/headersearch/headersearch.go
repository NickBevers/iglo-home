// Package headersearch draws the shared search control beside Settings.
package headersearch

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func Draw(dst *image.RGBA, focused bool) image.Rectangle {
	top := theme.SectionHeaderCenterY - theme.SettingsGearSize/2
	box := image.Rect(theme.SectionSearchLeft, top, theme.SectionSearchRight, top+theme.SettingsGearSize)
	fill, border, edge := theme.SelectedSurface, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.RowRadius, edge, border, fill)
	radius, stroke := theme.SectionSearchRadius, theme.SectionSearchStroke
	center := image.Pt((box.Min.X+box.Max.X)/2-stroke, theme.SectionHeaderCenterY-stroke)
	lens := image.Rectangle{Min: center.Sub(image.Pt(radius, radius)), Max: center.Add(image.Pt(radius, radius))}
	paint.Outlined(dst, lens, radius, stroke, theme.Text, fill)
	paint.Stroke(dst, center.Add(image.Pt(radius-stroke, radius-stroke)), center.Add(image.Pt(radius+stroke, radius+stroke)), stroke, theme.Text)
	return box
}
