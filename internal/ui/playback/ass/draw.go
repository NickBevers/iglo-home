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

func RoundRect(out *strings.Builder, x0, y0, x1, y1, radius int, ink color.RGBA) {
	w, h := x1-x0, y1-y0
	r := min(radius, w/2, h/2)
	k := r * 55 / 100
	fmt.Fprintf(out, "{\\an7\\pos(%d,%d)\\bord0\\shad0\\1c&H%02X%02X%02X&\\p1}m %d 0 l %d 0 b %d 0 %d %d %d %d l %d %d b %d %d %d %d %d %d l %d %d b %d %d 0 %d 0 %d l 0 %d b 0 %d %d 0 %d 0{\\p0}\n",
		x0, y0, ink.B, ink.G, ink.R, r, w-r, w-r+k, w, r-k, w, r, w, h-r, w, h-r+k, w-r+k, h, w-r, h, r, h, r-k, h, h-r+k, h-r, r, r-k, r-k, r)
}

// PlainText keeps untrusted titles from becoming ASS override tags.
func PlainText(value string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch r {
		case '{', '}', '\\':
			return ' '
		}
		return r
	}, value)), " ")
}
