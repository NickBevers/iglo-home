// Package playbackdefaults draws the category and track preference editor.
package playbackdefaults

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Category struct {
	Label, Audio, Subtitles string
}

type Categories [4]Category

type View struct {
	Focused, Editing bool
	Category, Field  int
}

type Screen struct {
	regular, bold *text.Fonts
}

func New(regular, bold *text.Fonts) Screen {
	return Screen{regular: regular, bold: bold}
}

func (s Screen) Draw(dst *image.RGBA, categories Categories, view View) {
	y := theme.SettingsRailContentY
	info := "Choose a category to set its starting audio and subtitles."
	if view.Editing {
		info = categories[view.Category].Label
	}
	s.bold.Draw(dst, image.Pt(theme.FilmRailContentLeft, y+theme.SettingsSectionText), theme.SettingsSectionText, theme.Text, info)
	y += theme.SettingsSectionHeight
	if view.Editing {
		category := categories[view.Category]
		s.row(dst, y, "Audio", "‹  "+category.Audio+"  ›", view.Focused && view.Field == 0)
		y += theme.SettingsDetailRow + theme.SettingsTabGap
		s.row(dst, y, "Subtitles", "‹  "+category.Subtitles+"  ›", view.Focused && view.Field == 1)
		y += theme.SettingsDetailRow
		s.regular.Draw(dst, image.Pt(theme.FilmRailContentLeft, y+theme.SettingsSectionHeight), theme.SettingsBodyText, theme.Secondary, "Left or Right changes · OK saves · Back cancels")
		return
	}
	for i, category := range categories {
		s.row(dst, y, category.Label, category.Audio+"  ·  "+category.Subtitles, view.Focused && view.Category == i)
		y += theme.SettingsDetailRow + theme.SettingsTabGap
	}
	s.regular.Draw(dst, image.Pt(theme.FilmRailContentLeft, y+theme.SettingsSectionHeight), theme.SettingsBodyText, theme.Secondary, "Changes apply the next time a video starts.")
}

func (s Screen) row(dst *image.RGBA, y int, label, value string, focused bool) {
	box := image.Rect(theme.FilmRailContentLeft, y, theme.Right, y+theme.SettingsDetailRow)
	fill, border, edge := theme.SettingsPanel, theme.DashboardBorder, theme.HintCapBorder
	if focused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.SettingsRadius, edge, border, fill)
	mid := (box.Min.Y + box.Max.Y) / 2
	labelBaseline := s.bold.CenteredBaseline(theme.SettingsLabelText, mid, label)
	s.bold.Draw(dst, image.Pt(box.Min.X+theme.SettingsRowPad, labelBaseline), theme.SettingsLabelText, theme.Text, label)
	right := box.Max.X - theme.SettingsRowPad
	valueBaseline := s.regular.CenteredBaseline(theme.SettingsBodyText, mid, value)
	s.regular.Draw(dst, image.Pt(right-s.regular.Width(theme.SettingsBodyText, value), valueBaseline), theme.SettingsBodyText, theme.Secondary, value)
}
