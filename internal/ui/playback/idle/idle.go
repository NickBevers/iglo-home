// Package idle draws the paused film cover on mpv's existing OSD plane.
package idle

import (
	"fmt"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/idlemark"
	"github.com/NickBevers/iglo-home/internal/ui/playback/ass"
)

// Dim maps the menu's RGB percentage to ASS transparency. The TV's
// HDR tone mapping determines how bright the final picture looks.
func Dim(percent int) string {
	var out strings.Builder
	ass.Rect(&out, 0, 0, theme.Width, theme.Height, theme.OLEDBlack, (255*percent+50)/100)
	return out.String()
}

func Deep(position int) string {
	mark := idlemark.Bounds(position)
	ink := theme.OLEDMark
	// Draw the two semicircles of the Iglo arch.
	return Dim(0) + fmt.Sprintf(`{\an7\pos(%d,%d)\bord0\shad0\1c&H%02X%02X%02X&\p1}m 0 42 b 0 19 19 0 42 0 b 65 0 84 19 84 42 l 56 42 b 56 34 50 28 42 28 b 34 28 28 34 28 42 l 0 42{\p0}`, mark.Min.X, mark.Min.Y, ink.B, ink.G, ink.R)
}
