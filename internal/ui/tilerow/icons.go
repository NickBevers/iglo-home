package tilerow

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

type Icon int

const (
	Film Icon = iota
	Music
	Games
	Settings
)

func drawIcon(dst *image.RGBA, bounds image.Rectangle, icon Icon, ink color.RGBA) {
	// Paths use a 24 unit design grid and scale with the theme.
	origin := bounds.Min.Add(image.Pt((bounds.Dx()-theme.IconSize)/2, (bounds.Dy()-theme.IconSize)/2))
	point := func(x, y int) image.Point {
		return origin.Add(image.Pt(x*theme.IconSize/24, y*theme.IconSize/24))
	}
	path := func(points ...image.Point) {
		for i := 1; i < len(points); i++ {
			paint.Stroke(dst, points[i-1], points[i], theme.IconStroke, ink)
		}
	}
	dot := func(p image.Point) {
		size := theme.IconStroke
		paint.Rounded(dst, image.Rectangle{Min: p, Max: p}.Inset(-size), size, ink)
	}

	switch icon {
	case Film:
		path(point(3, 5), point(21, 5), point(21, 19), point(3, 19), point(3, 5))
		path(point(10, 9), point(15, 12), point(10, 15), point(10, 9))
	case Music:
		path(point(8, 18), point(8, 6), point(19, 3), point(19, 15))
		path(point(8, 10), point(19, 7))
		dot(point(7, 18))
		dot(point(18, 15))
	case Games:
		path(point(6, 6), point(18, 6), point(21, 9), point(23, 16), point(21, 19),
			point(18, 18), point(15, 15), point(9, 15), point(6, 18), point(3, 19),
			point(1, 16), point(3, 9), point(6, 6))
		path(point(5, 11), point(11, 11))
		path(point(8, 8), point(8, 14))
		path(point(15, 10), point(16, 10))
		path(point(18, 12), point(19, 12))
	case Settings:
		for i, y := range []int{6, 12, 18} {
			control := []int{8, 16, 11}[i]
			path(point(3, y), point(21, y))
			dot(point(control, y))
		}
	}
}
