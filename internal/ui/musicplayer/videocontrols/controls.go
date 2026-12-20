// Package videocontrols draws the transient transport over the music video.
package videocontrols

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
)

type Control int

const (
	Previous Control = iota
	Toggle
	Next
	VideoOff
)

func Draw(focus Control, playing bool) string {
	var out strings.Builder
	const y = theme.Bottom - theme.MusicControlSize/2
	const step = theme.MusicControlSize + theme.MusicControlGap
	const radius = theme.MusicControlSize / 2
	const icon = theme.MusicIconSize / 2
	for control := Previous; control <= VideoOff; control++ {
		x := theme.Width/2 + (2*int(control)-int(VideoOff))*step/2
		fill, ink := theme.MusicRaised, theme.MusicText
		if control == focus {
			fill, ink = theme.MusicMint, theme.MusicOnMint
		}
		ass.RoundRect(&out, x-radius, y-radius, x+radius, y+radius, radius, fill)
		switch control {
		case Previous:
			ass.Rect(&out, x-icon, y-icon, x-icon+theme.FocusRing, y+icon, ink, 0)
			triangle(&out, x+theme.FocusRing, y, -icon, icon, ink)
		case Next:
			ass.Rect(&out, x+icon-theme.FocusRing, y-icon, x+icon, y+icon, ink, 0)
			triangle(&out, x-theme.FocusRing, y, icon, icon, ink)
		case VideoOff:
			stroke := theme.FocusRing
			ass.RoundRect(&out, x-icon-stroke, y-icon, x+icon+stroke, y+icon, stroke, ink)
			ass.Rect(&out, x-icon, y-icon+stroke, x+icon, y+icon-stroke, fill, 0)
			ass.Rect(&out, x-icon/2, y-stroke/2, x+icon/2, y+stroke/2, ink, 0)
		case Toggle:
			if playing {
				bar := icon / 2
				ass.Rect(&out, x-icon, y-icon, x-icon+bar, y+icon, ink, 0)
				ass.Rect(&out, x+icon-bar, y-icon, x+icon, y+icon, ink, 0)
			} else {
				triangle(&out, x, y, icon, icon, ink)
			}
		}
	}
	return out.String()
}

func triangle(out *strings.Builder, x, y, dx, dy int, ink color.RGBA) {
	width := 2 * max(dx, -dx)
	base, tip := 0, width
	if dx < 0 {
		base, tip = width, 0
	}
	fmt.Fprintf(out, "{\\an7\\pos(%d,%d)\\bord0\\shad0\\1c&H%02X%02X%02X&\\p1}m %d 0 l %d %d %d %d{\\p0}\n",
		x-width/2, y-dy, ink.B, ink.G, ink.R, base, tip, dy, base, 2*dy)
}
