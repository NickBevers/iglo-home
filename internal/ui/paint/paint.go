// Package paint fills rectangles, rounded shapes and strokes.
package paint

import (
	"image"
	"image/color"
	"image/draw"
)

func Fill(dst *image.RGBA, rect image.Rectangle, ink color.RGBA) {
	draw.Draw(dst, rect, image.NewUniform(ink), image.Point{}, draw.Src)
}

func Rounded(dst *image.RGBA, rect image.Rectangle, radius int, ink color.RGBA) {
	rounded(dst, rect, radius, image.NewUniform(ink))
}

// Outlined fills a rounded rectangle and draws a border of width inside it.
func Outlined(dst *image.RGBA, rect image.Rectangle, radius, width int, border, fill color.RGBA) {
	Rounded(dst, rect, radius, border)
	Rounded(dst, rect.Inset(width), max(0, radius-width), fill)
}

func rounded(dst *image.RGBA, rect image.Rectangle, radius int, ink *image.Uniform) {
	radius = min(radius, rect.Dx()/2, rect.Dy()/2)
	middle := image.Rect(rect.Min.X, rect.Min.Y+radius, rect.Max.X, rect.Max.Y-radius)
	draw.Draw(dst, middle, ink, image.Point{}, draw.Src)
	for row, inset := 0, radius; row < radius; row++ {
		y := radius - row - 1
		for inset > 0 && (radius-inset+1)*(radius-inset+1)+y*y <= radius*radius {
			inset--
		}
		top, bottom := rect.Min.Y+row, rect.Max.Y-row-1
		draw.Draw(dst, image.Rect(rect.Min.X+inset, top, rect.Max.X-inset, top+1), ink, image.Point{}, draw.Src)
		draw.Draw(dst, image.Rect(rect.Min.X+inset, bottom, rect.Max.X-inset, bottom+1), ink, image.Point{}, draw.Src)
	}
}

// Shaded is Rounded with a colour that goes from the top to the bottom.
func Shaded(dst *image.RGBA, rect image.Rectangle, radius int, top, bottom color.RGBA) {
	between := func(a, b uint8, row int) uint8 { return uint8(int(a) + (int(b)-int(a))*row/max(1, rect.Dy()-1)) }
	for row := range rect.Dy() {
		inset := 0
		if y := max(radius-row, row-(rect.Dy()-1-radius)); y > 0 {
			for (radius-inset)*(radius-inset)+y*y > radius*radius {
				inset++
			}
		}
		Fill(dst, image.Rect(rect.Min.X+inset, rect.Min.Y+row, rect.Max.X-inset, rect.Min.Y+row+1),
			color.RGBA{R: between(top.R, bottom.R, row), G: between(top.G, bottom.G, row), B: between(top.B, bottom.B, row), A: 255})
	}
}

func Stroke(dst *image.RGBA, a, b image.Point, thickness int, ink color.RGBA) {
	dx, dy := b.X-a.X, b.Y-a.Y
	steps := max(abs(dx), abs(dy), 1)
	brush := image.NewUniform(ink)
	for i := 0; i <= steps; i++ {
		point := image.Pt(a.X+dx*i/steps, a.Y+dy*i/steps)
		rounded(dst, image.Rectangle{Min: point, Max: point}.Inset(-thickness/2), thickness/2, brush)
	}
}

func abs(n int) int {
	return max(n, -n)
}

// Spans gives the rows of a rounded rectangle. A label only rounds its lower
// corners, so skip leaves rows out at the top.
func Spans(area image.Rectangle, radius, skip int, paint func(y, from, to int)) {
	for row := skip; row < area.Dy(); row++ {
		away := max(radius-row, row-(area.Dy()-1-radius), 0) // from the straight part
		inset := 0
		for away > 0 && (radius-inset)*(radius-inset)+away*away > radius*radius {
			inset++
		}
		paint(area.Min.Y+row, area.Min.X+inset, area.Max.X-inset)
	}
}

// Blend gives the colour that is part of the way from a to b.
func Blend(a, b color.RGBA, part float64) color.RGBA {
	channel := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*part + .5) }
	return color.RGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: 255}
}
