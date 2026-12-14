package musicbrowse

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicqueue"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

const (
	PlayAll    = "PlayAll"
	Shuffle    = "Shuffle"
	AddToQueue = "AddToQueue"
)

func actionIcon(kind string) func(*image.RGBA, image.Point, color.RGBA) {
	switch kind {
	case PlayAll:
		return playIcon
	case Shuffle:
		return shuffleIcon
	case AddToQueue:
		return addIcon
	}
	return nil
}

func playIcon(dst *image.RGBA, center image.Point, ink color.RGBA) {
	r := theme.MusicActionIconSize/2 - 1
	for y := -r; y <= r; y++ {
		width := 2 * (r - max(y, -y))
		x := center.X - r
		paint.Fill(dst, image.Rect(x, center.Y+y, x+width+1, center.Y+y+1), ink)
	}
}

func shuffleIcon(dst *image.RGBA, center image.Point, ink color.RGBA) {
	r := (theme.MusicActionIconSize - theme.MusicActionIconStroke) / 2
	musicqueue.DrawShuffle(dst, center, ink, r, theme.MusicActionIconStroke)
}

func addIcon(dst *image.RGBA, center image.Point, ink color.RGBA) {
	stroke := theme.MusicActionIconStroke
	r := (theme.MusicActionIconSize - stroke) / 2
	line := func(from, to image.Point) {
		paint.Stroke(dst, center.Add(from), center.Add(to), stroke, ink)
	}
	line(image.Pt(-r, -r), image.Pt(r/2, -r))
	line(image.Pt(-r, 0), image.Pt(0, 0))
	line(image.Pt(-r, r), image.Pt(-r/3, r))
	line(image.Pt(r/4, r/2), image.Pt(r, r/2))
	line(image.Pt(r*2/3, 0), image.Pt(r*2/3, r))
}
