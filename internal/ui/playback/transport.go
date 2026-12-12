package playback

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
)

// Transport is the brief feedback for a playback toggle.
type Transport uint8

const (
	NoTransport Transport = iota
	ShowPlay
	ShowPause
)

var transportArt = [...]string{
	NoTransport: "",
	ShowPlay:    drawTransport(false),
	ShowPause:   drawTransport(true),
}

func drawTransport(paused bool) string {
	var out strings.Builder
	x, y := theme.Width/2, theme.Height/2
	radius := theme.PlaybackFeedbackRadius
	edge := 2 * radius
	// A cubic quarter-circle uses handles just over half the radius.
	handle := radius * 552 / 1000
	a, b := radius-handle, radius+handle
	path := fmt.Sprintf("m %d 0 b %d 0 %d %d %d %d %d %d %d %d %d %d %d %d 0 %d 0 %d 0 %d %d 0 %d 0",
		radius, b, edge, a, edge, radius, edge, b, b, edge, radius, edge, a, edge, b, radius, a, a, radius)
	vector(&out, x-radius, y-radius, theme.MusicMint, path)
	half := theme.PlaybackFeedbackIcon / 2
	if paused {
		stroke := theme.PlaybackFeedbackStroke
		ass.Rect(&out, x-half, y-half, x-half+stroke, y+half, theme.MusicOnMint, 0)
		ass.Rect(&out, x+half-stroke, y-half, x+half, y+half, theme.MusicOnMint, 0)
	} else {
		vector(&out, x-half+theme.PlaybackFeedbackStroke/2, y-half, theme.MusicOnMint,
			fmt.Sprintf("m 0 0 l %d %d 0 %d", 2*half, half, 2*half))
	}
	return out.String()
}

func vector(out *strings.Builder, x, y int, ink color.RGBA, path string) {
	fmt.Fprintf(out, "{\\an7\\pos(%d,%d)\\bord0\\shad0\\1c&H%02X%02X%02X&\\1a&H00&\\p1}%s{\\p0}\n",
		x, y, ink.B, ink.G, ink.R, path)
}
