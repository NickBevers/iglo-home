// Package musiccover draws artwork and the Music placeholder.
package musiccover

import (
	"image"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// DrawArtwork fits a cover inside its tile without drawing the placeholder.
func DrawArtwork(dst *image.RGBA, box image.Rectangle, cover image.Image) {
	if cover.Bounds().Size() == box.Size() {
		draw.Draw(dst, box, cover, cover.Bounds().Min, draw.Over)
	} else {
		artwork.ContainClipped(dst, box, cover)
	}
}

func Draw(dst *image.RGBA, box image.Rectangle, cover image.Image) {
	paint.Rounded(dst, box, theme.RowRadius, theme.MusicRaised)
	if cover != nil {
		DrawArtwork(dst, box, cover)
		return
	}
	unit := theme.MusicBrowseDot
	x, y := box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2
	paint.Rounded(dst, image.Rect(x-3*unit, y+unit, x+unit, y+4*unit), unit, theme.MusicMuted)
	paint.Fill(dst, image.Rect(x, y-4*unit, x+unit, y+2*unit), theme.MusicMuted)
	paint.Fill(dst, image.Rect(x, y-4*unit, x+3*unit, y-3*unit), theme.MusicMuted)
}
