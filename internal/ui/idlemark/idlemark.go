// Package idlemark places a faint Iglo arch on the idle screen.
package idlemark

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Bounds visits every cell in a 7 by 5 grid before returning to the center.
func Bounds(position int) image.Rectangle {
	x := (3 + 3*position) % 7
	y := (2 + 2*position) % 5
	left := theme.Left + (theme.Right-theme.Left)*(2*x+1)/14 - theme.OLEDMarkWidth/2
	top := theme.SafeY + (theme.Bottom-theme.SafeY)*(2*y+1)/10 - theme.OLEDMarkHeight/2
	return image.Rect(left, top, left+theme.OLEDMarkWidth, top+theme.OLEDMarkHeight)
}

func Draw(dst *image.RGBA, area image.Rectangle) {
	radius := area.Dy()
	hole := radius / 3
	for y := 0; y < radius; y++ {
		for x := -radius; x < radius; x++ {
			distance := x*x + y*y
			if distance >= hole*hole && distance < radius*radius {
				dst.SetRGBA(area.Min.X+radius+x, area.Max.Y-1-y, theme.OLEDMark)
			}
		}
	}
}
