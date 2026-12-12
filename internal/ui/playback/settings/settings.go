// Package settings draws the audio and subtitle picker over video.
package settings

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
)

type Option struct {
	ID     int
	Label  string
	Active bool
}

type Panel struct {
	Audio   bool
	Options []Option
	Focus   int
	Status  string
}

func (p Panel) ASS() string {
	var out strings.Builder
	start := max(0, p.Focus-theme.PlaybackSettingsRows+1)
	end := min(len(p.Options), start+theme.PlaybackSettingsRows)
	pad := theme.PlaybackSettingsPadding
	left := (theme.Width - theme.PlaybackSettingsWidth) / 2
	right := left + theme.PlaybackSettingsWidth
	height := 5*pad + theme.PlaybackSettingsTabH + theme.PlaybackSettingsRows*theme.PlaybackSettingsRow + 2*theme.MinText
	top := (theme.Height - height) / 2
	bottom := top + height
	ass.Rect(&out, 0, 0, theme.Width, theme.Height, theme.PlaybackTextOutlineColor, theme.PlaybackSettingsScrim)
	ass.Rect(&out, left, top, right, bottom, theme.PlaybackTrack, 0)
	ass.Rect(&out, left+1, top+1, right-1, bottom-1, theme.PlaybackShade, 0)
	text(&out, 4, left+pad, top+pad+theme.MinText/2, theme.PlaybackSettingsTitle, theme.Text, "Playback settings")

	y := top + 2*pad + theme.MinText
	for i, title := range []string{"Subtitles", "Audio"} {
		x := left + pad + i*(theme.PlaybackSettingsTab+pad/2)
		ink := theme.Text
		if p.Audio == (i == 1) {
			ass.Rect(&out, x, y, x+theme.PlaybackSettingsTab, y+theme.PlaybackSettingsTabH, theme.Focus, 0)
			ink = theme.PlaybackTextOutlineColor
		}
		text(&out, 5, x+theme.PlaybackSettingsTab/2, y+theme.PlaybackSettingsTabH/2, theme.MinText, ink, title)
	}
	y += theme.PlaybackSettingsTabH + pad/2
	if len(p.Options) == 0 {
		text(&out, 4, left+pad, y+theme.PlaybackSettingsRow/2, theme.MinText, theme.Text, "No tracks available")
	}
	for i, option := range p.Options[start:end] {
		if start+i == p.Focus {
			ass.Rect(&out, left+pad, y, right-pad, y+theme.PlaybackSettingsRow, theme.Focus, 0)
			ass.Rect(&out, left+pad+theme.FocusRing, y+theme.FocusRing, right-pad-theme.FocusRing, y+theme.PlaybackSettingsRow-theme.FocusRing, theme.PlaybackShade, 0)
		}
		mid := y + theme.PlaybackSettingsRow/2
		label := fmt.Sprintf("{\\clip(%d,%d,%d,%d)}%s", left+pad, y, right-2*pad-3*theme.MinText, y+theme.PlaybackSettingsRow, option.Label)
		text(&out, 4, left+pad+pad/2, mid, theme.MinText, theme.Text, label)
		if option.Active {
			text(&out, 6, right-pad-pad/2, mid, theme.MinText, theme.Focus, "Active")
		}
		y += theme.PlaybackSettingsRow
	}
	status := p.Status
	if status == "" {
		status = "← → Tabs     ↑ ↓ Tracks     OK Select     Back"
	}
	text(&out, 4, left+pad, bottom-pad-theme.MinText/2, theme.MinText, theme.Text, status)
	if len(p.Options) > theme.PlaybackSettingsRows {
		text(&out, 6, right-pad, bottom-pad-theme.MinText/2, theme.MinText, theme.Text, fmt.Sprintf("%d / %d", p.Focus+1, len(p.Options)))
	}
	return out.String()
}

func text(out *strings.Builder, align, x, y, size int, ink color.RGBA, value string) {
	fmt.Fprintf(out, "{\\an%d\\pos(%d,%d)\\fs%d\\shad0\\bord0\\1c&H%02X%02X%02X&}%s\n", align, x, y, size, ink.B, ink.G, ink.R, value)
}
