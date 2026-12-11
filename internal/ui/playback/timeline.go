// Package playback draws the timeline using mpv's ASS overlay.
package playback

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Timeline uses whole seconds so normal playback repaints at most once a second.
type Timeline struct {
	Position  int
	Duration  int
	Jump      int
	Paused    bool
	Transport Transport
}

var gradient = drawGradient()

func (t Timeline) ASS() string {
	var out strings.Builder
	out.Grow(len(gradient) + 620)
	out.WriteString(gradient)
	label(&out, 1, theme.Left, clock(t.Position))
	if t.Duration > 0 {
		label(&out, 3, theme.Right, clock(t.Duration))
	}
	switch {
	case t.Jump != 0:
		label(&out, 2, theme.Width/2, jumpLabel(t.Jump))
	case t.Paused:
		label(&out, 2, theme.Width/2, "Paused")
	}
	rect(&out, theme.Left, theme.PlaybackTrackY, theme.Right, theme.PlaybackTrackY+theme.PlaybackTrackHeight, theme.PlaybackTrack, 0)
	if t.Duration > 0 {
		width := theme.Right - theme.Left
		at := theme.Left + int(float64(width)*min(1, max(0, float64(t.Position)/float64(t.Duration))))
		if at > theme.Left {
			rect(&out, theme.Left, theme.PlaybackTrackY, at, theme.PlaybackTrackY+theme.PlaybackTrackHeight, theme.Focus, 0)
		}
		left := min(theme.Right-theme.PlaybackThumbWidth, max(theme.Left, at-theme.PlaybackThumbWidth/2))
		top := theme.PlaybackTrackY - (theme.PlaybackThumbHeight-theme.PlaybackTrackHeight)/2
		rect(&out, left, top, left+theme.PlaybackThumbWidth, top+theme.PlaybackThumbHeight, theme.Text, 0)
	}
	out.WriteString(transportArt[t.Transport])
	return out.String()
}

func drawGradient() string {
	var out strings.Builder
	top := theme.Height - theme.PlaybackPanelHeight
	for y := top; y < theme.Height; y += theme.PlaybackGradientStep {
		bottom := min(y+theme.PlaybackGradientStep, theme.Height)
		alpha := 255 * (theme.Height - bottom) / (theme.PlaybackPanelHeight - theme.PlaybackGradientStep)
		rect(&out, 0, y, theme.Width, bottom, theme.PlaybackShade, alpha)
	}
	return out.String()
}

func rect(out *strings.Builder, x0, y0, x1, y1 int, ink color.RGBA, transparency int) {
	fmt.Fprintf(out, "{\\an7\\pos(%d,%d)\\bord0\\shad0\\1c&H%02X%02X%02X&\\1a&H%02X&\\p1}m 0 0 l %d 0 %d %d 0 %d{\\p0}\n",
		x0, y0, ink.B, ink.G, ink.R, transparency, x1-x0, x1-x0, y1-y0, y1-y0)
}

func label(out *strings.Builder, align, x int, value string) {
	ink, edge := theme.Text, theme.PlaybackTextOutlineColor
	fmt.Fprintf(out, "{\\an%d\\pos(%d,%d)\\fs%d\\shad0\\bord%d\\1c&H%02X%02X%02X&\\3c&H%02X%02X%02X&}%s\n",
		align, x, theme.PlaybackTimeY, theme.PlaybackTimeSize, theme.PlaybackTextOutline, ink.B, ink.G, ink.R, edge.B, edge.G, edge.R, value)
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
