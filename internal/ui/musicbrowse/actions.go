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
		return musicqueue.DrawShuffle
	case AddToQueue:
		return addIcon
	}
	return nil
}

func playIcon(dst *image.RGBA, center image.Point, ink color.RGBA) {
	r := theme.MusicIconSize/2 - theme.MusicQueueStroke/2
	for y := -r; y <= r; y++ {
		width := 2 * (r - max(y, -y))
		x := center.X - r*2/3
		paint.Fill(dst, image.Rect(x, center.Y+y, x+width+1, center.Y+y+1), ink)
	}
}

func addIcon(dst *image.RGBA, center image.Point, ink color.RGBA) {
	r := theme.MusicIconSize / 2
	stroke := theme.MusicQueueStroke
	line := func(x, y, x2, y2 int) {
		paint.Stroke(dst, center.Add(image.Pt(x, y)), center.Add(image.Pt(x2, y2)), stroke, ink)
	}
	line(-r, -r*2/3, r/2, -r*2/3)
	line(-r, 0, 0, 0)
	line(-r, r*2/3, -r/3, r*2/3)
	line(r/4, r/2, r, r/2)
	line(r*2/3, 0, r*2/3, r)
}
