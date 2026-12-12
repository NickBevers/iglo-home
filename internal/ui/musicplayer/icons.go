package musicplayer

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func icon(dst *image.RGBA, center image.Point, entry int, playing bool, ink color.RGBA) {
	half := theme.MusicIconSize / 2
	x, y := center.X-half, center.Y-half
	width := theme.MusicIconStroke
	switch {
	case entry == Toggle && playing:
		paint.Fill(dst, image.Rect(x+width, y, x+2*width, y+2*half), ink)
		paint.Fill(dst, image.Rect(x+2*half-2*width, y, x+2*half-width, y+2*half), ink)
	case entry == Stop:
		paint.Rounded(dst, image.Rect(x, y, x+2*half, y+2*half), width/2, ink)
	default:
		if entry == Toggle {
			// The wider left edge puts the center of the triangle a third of the way from its base.
			x += half / 3
		}
		if entry == Previous {
			paint.Fill(dst, image.Rect(x, y, x+width, y+2*half), ink)
		} else if entry == Next {
			paint.Fill(dst, image.Rect(x+2*half-width, y, x+2*half, y+2*half), ink)
		}
		for row := -half; row <= half; row++ {
			length := 2 * (half - max(row, -row))
			left := x
			if entry == Previous {
				left = x + 2*half - length
			}
			paint.Fill(dst, image.Rect(left, center.Y+row, left+length, center.Y+row+1), ink)
		}
	}
}
