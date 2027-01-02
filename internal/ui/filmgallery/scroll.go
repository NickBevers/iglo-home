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
	shift    image.Point
}

func (l Layout) ScrollDelta(count, before, focus int) int {
	if l.Landing != nil || l.Series != nil { // the series page draws its row in place
		return 0
	}
	oldFirst, _ := l.Visible(count, before)
	newFirst, _ := l.Visible(count, focus)
	return (newFirst - oldFirst) / l.Columns() * (l.cardHeight() + theme.FilmRowGap)
}

func (l Layout) cardHeight() int {
	switch l.Cards {
	case Landscape:
		return theme.FilmWideHeight
	default:
		return theme.FilmPosterCardHeight
	}
}

func (l Layout) cardWidth() int {
	switch l.Cards {
	case Landscape:
		return theme.FilmWideWidth
	default:
		return theme.FilmPosterCardWidth
	}
}

// cardGap is between two cards of a line.
func (l Layout) cardGap() int {
	if l.Cards == Landscape || l.Landing != nil {
		return theme.FilmWideGap
	}
	return theme.FilmCardGap
}

// ArtBox is the room that a card has for artwork.
func (l Layout) ArtBox() image.Point {
	switch {
	case l.Landing != nil:
		return image.Pt(theme.FilmWideWidth, theme.FilmWideHeight)
	}
	return image.Pt(l.cardWidth(), l.cardHeight())
}

func (l Layout) gridTop() int { return theme.FilmShelfTop }

func (l Layout) scrollBounds() image.Rectangle {
	return shelfArea()
}

// ScrollRegion is what slides when a move brings another line or page of tabs.
func (l Layout) ScrollRegion(count, before, focus, previousNavFirst int) (image.Rectangle, image.Point) {
	if l.Series != nil {
		return image.Rectangle{}, image.Point{}
	}
	if delta := l.ScrollDelta(count, before, focus); delta != 0 {
		return l.scrollBounds(), image.Pt(0, delta)
	}
	return image.Rectangle{}, image.Point{}
}

func (s *Scroll) CaptureBefore(frame *image.RGBA, area image.Rectangle) {
	if s.from == nil || s.from.Bounds() != area {
		s.from = image.NewRGBA(area)
		s.to = image.NewRGBA(area)
	}
	draw.Draw(s.from, area, frame, area.Min, draw.Src)
}

func (s *Scroll) Start(frame *image.RGBA, shift image.Point, now time.Time) {
	area := s.to.Bounds()
	s.shift = image.Pt(max(-area.Dx(), min(area.Dx(), shift.X)), max(-area.Dy(), min(area.Dy(), shift.Y)))
	s.start = now
	draw.Draw(s.to, area, frame, area.Min, draw.Src)
}

func (s *Scroll) Frame(dst *image.RGBA, now time.Time) (image.Rectangle, bool) {
	area := s.to.Bounds()
	t := min(1, max(0, float64(now.Sub(s.start))/float64(theme.FilmScrollDuration)))
	if t == 1 {
		draw.Draw(dst, area, s.to, area.Min, draw.Src)
		return area, false
	}
	ease := 1 - (1-t)*(1-t)*(1-t)
	move := image.Pt(int(math.Round(float64(s.shift.X)*ease)), int(math.Round(float64(s.shift.Y)*ease)))
	oldArea := area.Sub(move)
	newArea := area.Add(s.shift.Sub(move))
	copyShifted := func(source *image.RGBA, shifted image.Rectangle) {
		visible := shifted.Intersect(area)
		draw.Draw(dst, visible, source, area.Min.Add(visible.Min.Sub(shifted.Min)), draw.Src)
	}
	copyShifted(s.from, oldArea)
	copyShifted(s.to, newArea)
	return area, true
}
