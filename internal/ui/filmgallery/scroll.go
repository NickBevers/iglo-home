package filmgallery

import (
	"image"
	"image/draw"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Scroll moves between rendered viewports. Animation frames copy pixels,
// so poster images are only scaled when the destination is drawn.
type Scroll struct {
	from, to *image.RGBA
	start    time.Time
	delta    int
}

func (l Layout) ScrollDelta(count, before, focus int) int {
	if l.Landing != nil {
		return 0
	}
	oldFirst, _ := l.Visible(count, before)
	newFirst, _ := l.Visible(count, focus)
	return (newFirst - oldFirst) / l.Columns() * (l.cardHeight() + theme.FilmGap)
}

func (l Layout) cardHeight() int {
	switch l.Cards {
	case Landscape:
		return theme.FilmLandscapeHeight
	case Rows:
		return theme.FilmListCardHeight
	default:
		return theme.FilmGridHeight
	}
}

func scrollBounds() image.Rectangle {
	return image.Rect(theme.Left, theme.FilmGridTop+theme.MinText, theme.Right, theme.FilmGridBottom)
}

func (s *Scroll) CaptureBefore(frame *image.RGBA) {
	if s.from == nil {
		s.from = image.NewRGBA(scrollBounds())
		s.to = image.NewRGBA(scrollBounds())
	}
	draw.Draw(s.from, s.from.Bounds(), frame, s.from.Bounds().Min, draw.Src)
}

func (s *Scroll) Start(frame *image.RGBA, delta int, now time.Time) {
	area := scrollBounds()
	s.delta, s.start = max(-area.Dy(), min(area.Dy(), delta)), now
	draw.Draw(s.to, area, frame, area.Min, draw.Src)
}

func (s *Scroll) Frame(dst *image.RGBA, now time.Time) (image.Rectangle, bool) {
	area := scrollBounds()
	t := min(1, max(0, float64(now.Sub(s.start))/float64(theme.FilmScrollDuration)))
	if t == 1 {
		draw.Draw(dst, area, s.to, area.Min, draw.Src)
		return area, false
	}
	ease := 1 - (1-t)*(1-t)*(1-t)
	move := int(math.Round(float64(s.delta) * ease))
	oldArea := area.Add(image.Pt(0, -move))
	newArea := area.Add(image.Pt(0, s.delta-move))
	copyShifted := func(source *image.RGBA, shifted image.Rectangle) {
		visible := shifted.Intersect(area)
		draw.Draw(dst, visible, source, area.Min.Add(visible.Min.Sub(shifted.Min)), draw.Src)
	}
	copyShifted(s.from, oldArea)
	copyShifted(s.to, newArea)
	return area, true
}
