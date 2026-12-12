// Package ass draws primitives for mpv's ASS overlays.
package ass

import (
	"fmt"
	"image/color"
	"strings"
)

func Rect(out *strings.Builder, x0, y0, x1, y1 int, ink color.RGBA, transparency int) {
	fmt.Fprintf(out, "{\\an7\\pos(%d,%d)\\bord0\\shad0\\1c&H%02X%02X%02X&\\1a&H%02X&\\p1}m 0 0 l %d 0 %d %d 0 %d{\\p0}\n",
		x0, y0, ink.B, ink.G, ink.R, transparency, x1-x0, x1-x0, y1-y0, y1-y0)
}
