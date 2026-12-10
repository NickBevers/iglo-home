package scene

import (
	"image"
	"image/color"

	"golang.org/x/image/vector"

	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Prism projects the front and back faces of a plaque. The face stays parallel
// to the screen so labels can be drawn sharply at their native size.
type Prism struct {
	Front image.Rectangle
	back  image.Rectangle
}

func Plaque(front image.Rectangle, vanishing image.Point, depth int) Prism {
	const distance = 1000
	project := func(p image.Point) image.Point {
		return vanishing.Add(p.Sub(vanishing).Mul(distance).Div(distance + depth))
	}
	return Prism{Front: front, back: image.Rectangle{Min: project(front.Min), Max: project(front.Max)}}
}

func (p Prism) Bounds() image.Rectangle {
	return p.Front.Union(p.back)
}

func (p Prism) Draw(dst *image.RGBA, face, edge color.RGBA) {
	f, b := corners(p.Front), corners(p.back)
	for i := range f {
		next := (i + 1) % len(f)
		quad(dst, [4]image.Point{f[i], f[next], b[next], b[i]}, edge)
	}
	paint.Fill(dst, p.Front, face)
}

func corners(r image.Rectangle) [4]image.Point {
	return [4]image.Point{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}
}

func quad(dst *image.RGBA, points [4]image.Point, ink color.RGBA) {
	low, high := points[0], points[0]
	for _, point := range points[1:] {
		low = image.Pt(min(low.X, point.X), min(low.Y, point.Y))
		high = image.Pt(max(high.X, point.X), max(high.Y, point.Y))
	}
	box := image.Rectangle{Min: low, Max: high}
	if box.Empty() {
		return
	}
	raster := vector.NewRasterizer(box.Dx(), box.Dy())
	raster.MoveTo(float32(points[0].X-low.X), float32(points[0].Y-low.Y))
	for _, point := range points[1:] {
		raster.LineTo(float32(point.X-low.X), float32(point.Y-low.Y))
	}
	raster.ClosePath()
	raster.Draw(dst, box, image.NewUniform(ink), image.Point{})
}
