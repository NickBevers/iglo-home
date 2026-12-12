// Package playback draws the timeline using mpv's ASS overlay.
package playback

import (
	"fmt"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
)

// Timeline uses whole seconds so normal playback repaints at most once a second.
type Timeline struct {
	Position     int
	Duration     int
	Jump         int
	Paused       bool
	Transport    Transport
	SettingsOpen bool
	Title        string
}

var gradient = drawGradient()

func (t Timeline) ASS() string {
	var out strings.Builder
	out.Grow(len(gradient) + 620)
	out.WriteString(gradient)
	timestamp := clock(t.Position)
	if t.Duration > 0 {
		timestamp += " / " + clock(t.Duration)
	}
	clockX := theme.Left
	if title := ass.PlainText(t.Title); title != "" {
		runes := []rune(title)
		if len(runes) > 24 {
			title = string(runes[:23]) + "…"
		}
		clockX += theme.PlaybackTitleWidth
		label(&out, 1, theme.Left, fmt.Sprintf("{\\clip(%d,%d,%d,%d)}%s", theme.Left-4, theme.PlaybackTimeY-theme.PlaybackTimeSize*2,
			clockX-theme.MinText/2, theme.PlaybackTimeY+4, title))
	}
	label(&out, 1, clockX, timestamp)
	switch {
	case t.Jump != 0:
		label(&out, 2, theme.Width/2, jumpLabel(t.Jump))
	case t.Paused:
		label(&out, 2, theme.Width/2, "Paused")
	}
	ass.Rect(&out, theme.Left, theme.PlaybackTrackY, theme.Right, theme.PlaybackTrackY+theme.PlaybackTrackHeight, theme.PlaybackTrack, 0)
	if t.Duration > 0 {
		width := theme.Right - theme.Left
		at := theme.Left + int(float64(width)*min(1, max(0, float64(t.Position)/float64(t.Duration))))
		if at > theme.Left {
			ass.Rect(&out, theme.Left, theme.PlaybackTrackY, at, theme.PlaybackTrackY+theme.PlaybackTrackHeight, theme.Focus, 0)
		}
		left := min(theme.Right-theme.PlaybackThumbWidth, max(theme.Left, at-theme.PlaybackThumbWidth/2))
		top := theme.PlaybackTrackY - (theme.PlaybackThumbHeight-theme.PlaybackTrackHeight)/2
		ass.Rect(&out, left, top, left+theme.PlaybackThumbWidth, top+theme.PlaybackThumbHeight, theme.Text, 0)
	}
	buttonLeft := theme.Right - theme.PlaybackSettingsButtonWidth
	buttonTop := theme.PlaybackTimeY - theme.PlaybackSettingsButtonHeight + 8
	ass.RoundRect(&out, buttonLeft, buttonTop, theme.Right, buttonTop+theme.PlaybackSettingsButtonHeight, theme.PlaybackSettingsRadius, theme.DashboardBorder)
	ass.RoundRect(&out, buttonLeft+1, buttonTop+1, theme.Right-1, buttonTop+theme.PlaybackSettingsButtonHeight-1, theme.PlaybackSettingsRadius-1, theme.PlaybackDialogSurface)
	text(&out, 5, buttonLeft+theme.PlaybackSettingsButtonWidth/2, buttonTop+theme.PlaybackSettingsButtonHeight/2, theme.MinText, "↑ Settings")
	if !t.SettingsOpen {
		out.WriteString(transportArt[t.Transport])
	}
	return out.String()
}

func drawGradient() string {
	var out strings.Builder
	top := theme.Height - theme.PlaybackPanelHeight
	for y := top; y < theme.Height; y += theme.PlaybackGradientStep {
		bottom := min(y+theme.PlaybackGradientStep, theme.Height)
		alpha := 255 * (theme.Height - bottom) / (theme.PlaybackPanelHeight - theme.PlaybackGradientStep)
		ass.Rect(&out, 0, y, theme.Width, bottom, theme.PlaybackShade, alpha)
	}
	return out.String()
}

func label(out *strings.Builder, align, x int, value string) {
	text(out, align, x, theme.PlaybackTimeY, theme.PlaybackTimeSize, value)
}

func text(out *strings.Builder, align, x, y, size int, value string) {
	ink, edge := theme.Text, theme.PlaybackTextOutlineColor
	fmt.Fprintf(out, "{\\an%d\\pos(%d,%d)\\fs%d\\shad0\\bord%d\\1c&H%02X%02X%02X&\\3c&H%02X%02X%02X&}%s\n",
		align, x, y, size, theme.PlaybackTextOutline, ink.B, ink.G, ink.R, edge.B, edge.G, edge.R, value)
}

func clock(seconds int) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func jumpLabel(seconds int) string {
	if seconds > -60 && seconds < 60 {
		return fmt.Sprintf("%+d s", seconds)
	}
	if seconds < 0 {
		return "-" + clock(-seconds)
	}
	return "+" + clock(seconds)
}
