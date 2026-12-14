// Package settings draws the audio and subtitle dialog over video.
package settings

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
)

type Option struct {
	ID            int
	Label, Detail string
	Active        bool
}

type Panel struct {
	HomeFocused bool
	Audio       bool
	Options     []Option
	Focus       int
	First       int
	Status      string
}

var scrim = func() string {
	var out strings.Builder
	ass.Rect(&out, 0, 0, theme.Width, theme.Height, theme.PlaybackTextOutlineColor, theme.PlaybackSettingsScrim)
	return out.String()
}()

func Scrim() string { return scrim }

func (p Panel) ASS() string {
	var out strings.Builder
	start := min(max(0, p.First), max(0, len(p.Options)-theme.PlaybackSettingsRows))
	end := min(len(p.Options), start+theme.PlaybackSettingsRows)
	pad := theme.PlaybackSettingsPadding
	left := (theme.Width - theme.PlaybackSettingsWidth) / 2
	right, top := left+theme.PlaybackSettingsWidth, theme.PlaybackSettingsTop
	x0, x1 := left+pad, right-pad
	y := top + pad + theme.PlaybackSettingsTabH + theme.MinText + 3*theme.PlaybackSettingsRowGap
	rowHeight := theme.PlaybackSettingsRow
	if p.Audio {
		rowHeight = theme.PlaybackSettingsAudioRow
	}
	contentHeight := (end - start) * (rowHeight + theme.PlaybackSettingsRowGap)
	if end == start {
		contentHeight = 2 * theme.PlaybackSettingsRow
	}
	if p.Status != "" {
		contentHeight += theme.PlaybackSettingsAudioRow + theme.PlaybackSettingsRowGap
	}
	footer := y + contentHeight + 2*theme.PlaybackSettingsRowGap
	bottom := footer + pad + theme.MinText

	box(&out, left, top, right, bottom, theme.DashboardBorder, theme.PlaybackDialogSurface, 1)
	for i, title := range []string{"Subtitles", "Audio"} {
		x := x0 + i*(theme.PlaybackSettingsTab+theme.PlaybackSettingsRowGap*2)
		fill, border, ink := theme.SelectedSurface, theme.DashboardBorder, theme.Text
		edge := 1
		if p.Audio == (i == 1) {
			fill, border, ink = theme.Text, theme.Text, theme.Background
			if end == start && !p.HomeFocused {
				border, edge = theme.Focus, theme.FocusRing
			}
		}
		box(&out, x, top+pad, x+theme.PlaybackSettingsTab, top+pad+theme.PlaybackSettingsTabH, border, fill, edge)
		text(&out, 5, x+theme.PlaybackSettingsTab/2, top+pad+theme.PlaybackSettingsTabH/2, theme.MinText, ink, true, title)
	}
	homeLeft := x1 - theme.PlaybackSettingsTab
	fill, border, edge := theme.SelectedSurface, theme.DashboardBorder, theme.HintCapBorder
	if p.HomeFocused {
		fill, border, edge = theme.FocusSurface, theme.Focus, theme.FocusRing
	}
	box(&out, homeLeft, top+pad, x1, top+pad+theme.PlaybackSettingsTabH, border, fill, edge)
	text(&out, 5, (homeLeft+x1)/2, top+pad+theme.PlaybackSettingsTabH/2, theme.MinText, theme.Text, true, "Home")
	text(&out, 4, x0, y-theme.MinText/2-2*theme.PlaybackSettingsRowGap, theme.MinText, theme.Secondary, false, "Applies to this video")
	ass.Rect(&out, x0, y-theme.PlaybackSettingsRowGap, x1, y-theme.PlaybackSettingsRowGap+1, theme.DashboardBorder, 0)

	if p.Status != "" {
		box(&out, x0, y, x1, y+theme.PlaybackSettingsAudioRow, theme.PlaybackErrorBorder, theme.PlaybackErrorSurface, 1)
		text(&out, 4, x0+18, y+28, theme.MinText, theme.PlaybackErrorInk, true, "Couldn’t switch tracks")
		text(&out, 4, x0+18, y+65, theme.MinText, theme.PlaybackErrorInk, false, p.Status)
		y += theme.PlaybackSettingsAudioRow + theme.PlaybackSettingsRowGap
	}
	if end == start {
		title, instruction := "No subtitles available for this title", "Press Right to check audio tracks."
		if p.Audio {
			title, instruction = "No audio tracks available", "Press Left to check subtitle tracks."
		}
		box(&out, x0, y, x1, y+contentHeight, theme.DashboardBorder, theme.SelectedSurface, 1)
		text(&out, 4, x0+22, y+contentHeight/2-24, theme.MinText, theme.Text, true, title)
		text(&out, 4, x0+22, y+contentHeight/2+20, theme.MinText, theme.Secondary, false, instruction)
	}
	for i, option := range p.Options[start:end] {
		focused := start+i == p.Focus && !p.HomeFocused
		fill, border, ink := theme.SelectedSurface, theme.DashboardBorder, theme.Text
		edge := 1
		if option.Active {
			fill, border, ink = theme.SettingsReadyFill, theme.Ready, theme.SettingsReadyText
		}
		if focused {
			border, edge = theme.Focus, theme.FocusRing
			if !option.Active {
				fill = theme.FocusSurface
			}
		}
		box(&out, x0, y, x1, y+rowHeight, border, fill, edge)
		mid := y + rowHeight/2
		labelY := mid
		if option.Detail != "" {
			labelY -= theme.MinText / 2
			text(&out, 4, x0+18, mid+theme.MinText/2+4, theme.MinText, theme.Secondary, false, option.Detail)
		}
		rightLimit := x1 - 18
		if option.Active {
			rightLimit -= 140
			text(&out, 6, x1-18, mid, theme.MinText, theme.Ready, false, "✓ Active")
		}
		label := fmt.Sprintf("{\\clip(%d,%d,%d,%d)}%s", x0, y, rightLimit, y+rowHeight, option.Label)
		text(&out, 4, x0+18, labelY, theme.MinText, ink, option.Active || focused, label)
		y += rowHeight + theme.PlaybackSettingsRowGap
	}
	ass.Rect(&out, x0, footer, x1, footer+1, theme.DashboardBorder, 0)
	hint := "OK applies · Back returns"
	if p.Status != "" {
		hint = "OK retries · Back returns"
	}
	if len(p.Options) == 0 {
		hint = "← → Switch tabs · Back returns"
	} else {
		count := len(p.Options)
		label := fmt.Sprintf("%d tracks", count)
		if count == 1 {
			label = "1 track"
		}
		if count > theme.PlaybackSettingsRows {
			label = fmt.Sprintf("%d–%d of %d tracks", start+1, end, count)
		}
		text(&out, 4, x0, footer+pad/2+theme.MinText/2, theme.MinText, theme.Secondary, false, label)
	}
	if p.HomeFocused {
		hint = "OK goes home · Down returns to tracks"
	}
	text(&out, 6, x1, footer+pad/2+theme.MinText/2, theme.MinText, theme.Secondary, false, hint)
	return out.String()
}

func box(out *strings.Builder, x0, y0, x1, y1 int, border, fill color.RGBA, edge int) {
	r := theme.PlaybackSettingsRadius
	ass.RoundRect(out, x0, y0, x1, y1, r, border)
	ass.RoundRect(out, x0+edge, y0+edge, x1-edge, y1-edge, r-edge, fill)
}

func text(out *strings.Builder, align, x, y, size int, ink color.RGBA, strong bool, value string) {
	bold := 0
	if strong {
		bold = 1
	}
	fmt.Fprintf(out, "{\\an%d\\pos(%d,%d)\\fs%d\\b%d\\shad0\\bord0\\1c&H%02X%02X%02X&}%s\n", align, x, y, size, bold, ink.B, ink.G, ink.R, value)
}
