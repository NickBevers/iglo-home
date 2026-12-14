// Package musicbrowse draws and navigates the TV Music browsing shelves.
package musicbrowse

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicalbum"
	"github.com/NickBevers/iglo-home/internal/ui/musicdiscovery"
	"github.com/NickBevers/iglo-home/internal/ui/musicqueue"
)

type Shelf struct {
	Title               string
	Start, End, Columns int
	Cards               bool
	Directory           string
	RowsPerColumn       int
}

type Layout struct {
	Nav          int
	HeaderSearch bool
	Shelves      []Shelf
	BodyFocus    int
	Album        *musicalbum.Info
	Discovery    *musicdiscovery.Info
	Queue        *musicqueue.Info
}

func (s Shelf) height() int {
	if s.Directory != "" {
		return theme.MusicDiscoveryCardHeight
	}
	if s.Cards {
		return theme.MusicBrowseCardHeight
	}
	return theme.MusicBrowseSongHeight
}

func (s Shelf) heading() int {
	if s.Title != "" {
		return theme.MusicBrowseHeading
	}
	return 0
}

func (s Shelf) pitch() int { return s.height() + theme.MusicBrowseGap }
func (s Shelf) rows() int {
	if s.RowsPerColumn > 0 {
		return min(s.RowsPerColumn, s.End-s.Start)
	}
	return (s.End - s.Start + s.Columns - 1) / s.Columns
}

func (s Shelf) firstColumn(focus int) int {
	if s.RowsPerColumn == 0 || focus < s.Start || focus >= s.End {
		return 0
	}
	return max(0, (focus-s.Start)/s.RowsPerColumn-s.Columns+1)
}

func (s Shelf) position(index, focus int) (row, column int) {
	index -= s.Start
	if s.RowsPerColumn > 0 {
		return index % s.RowsPerColumn, index/s.RowsPerColumn - s.firstColumn(focus)
	}
	return index / s.Columns, index % s.Columns
}

func (l Layout) bodyFocus(focus int) int {
	if focus < l.Nav {
		return l.BodyFocus
	}
	return focus
}

func (l Layout) horizontalChanged(previous, focus int) bool {
	for _, shelf := range l.Shelves {
		if shelf.firstColumn(l.bodyFocus(previous)) != shelf.firstColumn(l.bodyFocus(focus)) {
			return true
		}
	}
	return false
}

func (l Layout) left() int {
	if l.Album != nil {
		return theme.MusicAlbumTracksLeft
	}
	return theme.Left
}

func (l Layout) top() int {
	if l.Queue != nil {
		return theme.MusicBrowseTop + theme.MusicQueueHeading
	}
	if l.Discovery != nil {
		return theme.MusicDiscoveryTop + theme.MusicDiscoveryHeroHeight + theme.MusicBrowseGap
	}
	if l.Nav == 0 && len(l.Shelves) > 0 && l.Shelves[0].Directory != "" {
		return theme.MusicDiscoveryTop
	}
	return theme.MusicBrowseTop
}

func (l Layout) tabCount() int {
	end := l.Nav
	if l.HeaderSearch {
		end--
	}
	if l.Queue != nil {
		end -= musicqueue.ControlCount
	}
	return end
}

func (l Layout) Walk(visit func(Shelf, int)) {
	y := 0
	for _, s := range l.Shelves {
		visit(s, y)
		y += s.heading() + s.rows()*s.pitch() + theme.MusicBrowseGap
	}
}

func (l Layout) Scroll(focus int) int {
	focus = l.bodyFocus(focus)
	scroll := 0
	l.Walk(func(s Shelf, y int) {
		if focus >= s.Start && focus < s.End {
			row, _ := s.position(focus, focus)
			bottom := y + s.heading() + row*s.pitch() + s.height()
			scroll = max(0, bottom-(theme.Bottom-l.top()))
		}
	})
	return scroll
}

func (l Layout) Visible(count, focus int) (int, int) {
	scroll := l.Scroll(focus)
	start, end := count, 0
	l.Walk(func(s Shelf, y int) {
		first, last := s.visibleWithin(y, scroll, l.bodyFocus(focus), theme.Bottom-l.top())
		if first < last {
			start, end = min(start, first), max(end, last)
		}
	})
	if end == 0 {
		return count, count
	}
	return start, end
}

func (s Shelf) visibleWithin(y, scroll, focus, height int) (int, int) {
	top := y + s.heading()
	if s.RowsPerColumn > 0 {
		if top+s.rows()*s.pitch() <= scroll || top >= scroll+height {
			return s.Start, s.Start
		}
		first := s.firstColumn(focus)
		return s.Start + first*s.RowsPerColumn, min(s.End, s.Start+(first+s.Columns)*s.RowsPerColumn)
	}
	// Skip the preceding row when the viewport starts in the gap.
	a := max(0, (scroll-top+theme.MusicBrowseGap)/s.pitch())
	b := min(s.rows(), (scroll+height-top+s.pitch()-1)/s.pitch())
	return min(s.End, s.Start+a*s.Columns), min(s.End, s.Start+max(0, b)*s.Columns)
}

func (l Layout) SearchIndex() int {
	if !l.HeaderSearch {
		return -1
	}
	return l.Nav - 1
}

func (l Layout) moveQueueHeader(count, focus int, kind input.Kind) int {
	firstControl := l.tabCount()
	lastControl := firstControl + musicqueue.ControlCount - 1
	if focus < firstControl {
		switch kind {
		case input.Left:
			return max(0, focus-1)
		case input.Right:
			if focus+1 < firstControl {
				return focus + 1
			}
			return l.SearchIndex()
		case input.Up:
			return l.SearchIndex()
		case input.Down:
			return firstControl
		}
	}
	if focus == l.SearchIndex() {
		switch kind {
		case input.Left:
			return firstControl - 1
		case input.Down:
			return lastControl
		}
		return focus
	}
	switch kind {
	case input.Left:
		return max(firstControl, focus-1)
	case input.Right:
		return min(lastControl, focus+1)
	case input.Up:
		if focus == lastControl && l.HeaderSearch {
			return l.SearchIndex()
		}
		return 1
	case input.Down:
		if count > l.Nav {
			return min(count-1, max(l.Nav, l.BodyFocus))
		}
	}
	return focus
}

func (l Layout) Move(count, focus int, kind input.Kind) int {
	if l.Queue != nil && focus < l.Nav {
		return l.moveQueueHeader(count, focus, kind)
	}

	if focus < l.Nav {
		switch kind {
		case input.Left:
			return max(0, focus-1)
		case input.Right:
			return min(l.Nav-1, focus+1)
		case input.Up:
			if l.HeaderSearch {
				return l.SearchIndex()
			}
		case input.Down:
			if count > l.Nav {
				return min(count-1, max(l.Nav, l.BodyFocus))
			}
		}
		return focus
	}
	for i, s := range l.Shelves {
		if focus < s.Start || focus >= s.End {
			continue
		}
		row, column := s.position(focus, focus)
		switch kind {
		case input.Left, input.Right:
			next := s.horizontalMove(focus, kind)
			if next != focus {
				return next
			}
		case input.Up:
			if row > 0 {
				return focus - s.rowStep()
			}
			if i > 0 {
				prev := l.Shelves[i-1]
				return prev.edge(column, true)
			}
			if l.Queue != nil {
				return l.tabCount()
			}
			if l.Nav > 0 {
				return 0
			}
		case input.Down:
			if row+1 < s.rows() && focus+s.rowStep() < s.End {
				return focus + s.rowStep()
			}
			if s.RowsPerColumn == 0 && row+1 < s.rows() {
				return s.End - 1
			}
			if i+1 < len(l.Shelves) {
				return l.Shelves[i+1].edge(column, false)
			}
		}
		break
	}
	return focus
}

func (s Shelf) rowStep() int {
	if s.RowsPerColumn > 0 {
		return 1
	}
	return s.Columns
}

func (s Shelf) edge(column int, last bool) int {
	column = min(column, s.Columns-1)
	if s.RowsPerColumn > 0 {
		start := min(s.Start+column*s.RowsPerColumn, s.Start+((s.End-s.Start-1)/s.RowsPerColumn)*s.RowsPerColumn)
		if last {
			return min(s.End-1, start+s.RowsPerColumn-1)
		}
		return start
	}
	row := 0
	if last {
		row = s.rows() - 1
	}
	return min(s.End-1, s.Start+row*s.Columns+column)
}

func (s Shelf) horizontalMove(focus int, kind input.Kind) int {
	index := focus - s.Start
	if s.RowsPerColumn > 0 {
		switch {
		case kind == input.Left && index >= s.RowsPerColumn:
			return focus - s.RowsPerColumn
		case kind == input.Right && (index/s.RowsPerColumn+1)*s.RowsPerColumn < s.End-s.Start:
			return min(s.End-1, focus+s.RowsPerColumn)
		}
		return focus
	}
	column := index % s.Columns
	if kind == input.Left && column > 0 {
		return focus - 1
	}
	if kind == input.Right && column+1 < s.Columns {
		return min(s.End-1, focus+1)
	}
	return focus
}
