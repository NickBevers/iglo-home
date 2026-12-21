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
	if l.Landing != nil {
		return 0
	}
	oldFirst, _ := l.Visible(count, before)
	newFirst, _ := l.Visible(count, focus)
	if g := l.Results; g != nil {
		return g.rows[g.rowAt(newFirst)].top - g.rows[g.rowAt(oldFirst)].top
	}
	if l.Series != nil {
		return (newFirst - oldFirst) * (theme.FilmSeriesRowHeight + theme.FilmSeriesRowGap)
	}
	return (newFirst - oldFirst) / l.Columns() * (l.cardHeight() + theme.FilmGap)
}

func (l Layout) cardHeight() int {
	switch l.Cards {
	case Squares:
		return theme.GameCardHeight
	case Consoles:
		return theme.GameConsoleHeight
	case Landscape:
		return theme.FilmLandscapeHeight
	case Rows:
		return theme.FilmListCardHeight
	default:
		return theme.FilmGridHeight
	}
}

func (l Layout) scrollBounds() image.Rectangle {
	if l.Series != nil {
		return image.Rect(theme.FilmSeriesEpisodesLeft, theme.FilmSeriesRowsTop, theme.Right, theme.FilmGridBottom)
	}
	return image.Rect(l.contentLeft(), l.gridTop()+theme.MinText, theme.Right, theme.FilmGridBottom)
}

func (l Layout) contentLeft() int {
	if l.SideRail {
		return theme.FilmRailContentLeft
	}
	return theme.Left
}

func (l Layout) gridTop() int {
	if l.SideRail {
		return theme.FilmRailTop + theme.MinText
	}
	return theme.FilmGridTop
}

func (l Layout) shelfTop() int {
	if l.SideRail {
		return theme.FilmRailTop
	}
	return theme.FilmNavTop + theme.FilmNavHeight
}

func (l Layout) cardWidth(columns int) int {
	return (theme.Right - l.contentLeft() - (columns-1)*theme.FilmGap) / columns
}

// ScrollRegion keeps the Search button outside the horizontal transition.
func (l Layout) ScrollRegion(count, before, focus, previousNavFirst int) (image.Rectangle, image.Point) {
	if previousNavFirst != l.NavFirst {
		if l.Series != nil {
			area := seriesTabArea()
			return area, image.Pt((l.NavFirst-previousNavFirst)*(theme.FilmSeriesTabWidth+theme.FilmSeriesNavGap), 0)
		}
		if l.SideRail {
			area := image.Rect(theme.Left, theme.FilmRailTop, theme.Left+theme.FilmRailWidth, theme.FilmGridBottom)
			return area, image.Pt(0, (l.NavFirst-previousNavFirst)*theme.FilmRailPitch)
		}
		right := theme.Right
		if l.SearchIndex() >= 0 {
			right -= theme.FilmNavSearchWidth + theme.FilmNavGap
		}
		area := image.Rect(theme.Left, theme.FilmNavTop, right, theme.FilmNavTop+theme.FilmNavHeight)
		return area, image.Pt(area.Dx()*(l.NavFirst-previousNavFirst)/theme.FilmNavColumns, 0)
	}
	if l.Cards == Consoles {
		oldFirst, _ := l.Visible(count, before)
		newFirst, _ := l.Visible(count, focus)
		if shift := newFirst - oldFirst; shift != 0 {
			top := l.gridTop() + theme.MinText
			area := image.Rect(l.contentLeft(), top, theme.Right, top+l.cardHeight())
			return area, image.Pt(shift*(l.cardWidth(l.Columns())+theme.FilmGap), 0)
		}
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
