package hero

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Ring goes around the cover that is selected. It is thin while something else
// has the keys.
func Ring(dst *image.RGBA, area image.Rectangle, accent color.RGBA, focused bool) {
	edge, width := theme.EventMuted, theme.GameRingRest
	if focused {
		edge, width = accent, theme.GameRing
	}
	ring(dst, area, theme.GameTileRadius, edge, width)
}

// Picture shows opaque art of the size of area with round corners. Art that is
// not bright steps back.
func Picture(dst *image.RGBA, area image.Rectangle, art *image.RGBA, bright bool) {
	paint.Spans(area, theme.GameTileRadius, 0, func(y, from, to int) {
		if y < dst.Rect.Min.Y || y >= dst.Rect.Max.Y {
			return
		}
		row := dst.Pix[dst.PixOffset(from, y):][:4*(to-from)]
		copy(row, art.Pix[art.PixOffset(art.Rect.Min.X+from-area.Min.X, art.Rect.Min.Y+y-area.Min.Y):])
		if bright {
			return
		}
		for i := 0; i+3 < len(row); i += 4 {
			pixel := row[i : i+3 : i+3]
			pixel[0] = uint8(uint(pixel[0]) * theme.GameTileDim >> 8)
			pixel[1] = uint8(uint(pixel[1]) * theme.GameTileDim >> 8)
			pixel[2] = uint8(uint(pixel[2]) * theme.GameTileDim >> 8)
		}
	})
}

// Window gives the part of a row of names that fits. The row only moves when the
// name after the selected one would not be on screen.
func Window(count, at int, width func(int) int, room, gap int) (first, end int) {
	used := -gap
	for i := range min(at+1, count-1) + 1 {
		used += gap + width(i)
	}
	for ; used > room && first < at; first++ {
		used -= width(first) + gap
	}
	used = -gap
	for end = first; end < count; end++ {
		if used += gap + width(end); used > room && end > first {
			break
		}
	}
	return first, end
}
