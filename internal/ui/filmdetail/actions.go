package filmdetail

import (
	"image"
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func drawActionIcon(dst *image.RGBA, center image.Point, kind ActionKind, ink color.RGBA) {
	radius := theme.FilmDetailIconSize / 2
	stroke := theme.FilmDetailIconStroke
	switch kind {
	case Restart:
		point := func(degrees int) image.Point {
			angle := float64(degrees) * math.Pi / 180
			return center.Add(image.Pt(int(math.Round(float64(radius)*math.Cos(angle))), int(math.Round(float64(radius)*math.Sin(angle)))))
		}
		last := point(220)
		for angle := 230; angle <= 530; angle += 10 {
			next := point(angle)
			paint.Stroke(dst, last, next, stroke, ink)
			last = next
		}
		tip := point(220)
		paint.Stroke(dst, tip, tip.Add(image.Pt(0, -radius/2)), stroke, ink)
		paint.Stroke(dst, tip, tip.Add(image.Pt(radius/2, 0)), stroke, ink)
	default:
		if kind == NextEpisode {
			paint.Fill(dst, image.Rect(center.X+radius-stroke, center.Y-radius, center.X+radius, center.Y+radius), ink)
			center.X -= stroke
			radius -= stroke
		}
		for y := -radius; y <= radius; y++ {
			width := 2 * (radius - max(y, -y))
			paint.Fill(dst, image.Rect(center.X-radius, center.Y+y, center.X-radius+width+1, center.Y+y+1), ink)
		}
	}
}
