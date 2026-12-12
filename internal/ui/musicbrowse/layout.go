// Package musicbrowse draws and navigates the TV Music browsing shelves.
package musicbrowse

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

type Shelf struct {
	Title               string
	Start, End, Columns int
	Cards               bool
}

type Layout struct {
	Nav       int
	Shelves   []Shelf
	BodyFocus int
}

func (s Shelf) height() int {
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
func (s Shelf) rows() int  { return (s.End - s.Start + s.Columns - 1) / s.Columns }

func (l Layout) Walk(visit func(Shelf, int)) {
	y := 0
	for _, s := range l.Shelves {
		visit(s, y)
		y += s.heading() + s.rows()*s.pitch() + theme.MusicBrowseGap
	}
}

func (l Layout) Scroll(focus int) int {
	if focus < l.Nav {
		focus = l.BodyFocus
	}
	scroll := 0
	l.Walk(func(s Shelf, y int) {
		if focus >= s.Start && focus < s.End {
			bottom := y + s.heading() + ((focus-s.Start)/s.Columns)*s.pitch() + s.height()
			scroll = max(0, bottom-(theme.Bottom-theme.MusicBrowseTop))
		}
	})
	return scroll
}

func (l Layout) Visible(count, focus int) (int, int) {
	scroll := l.Scroll(focus)
	start, end := count, 0
	l.Walk(func(s Shelf, y int) {
		first, last := s.visible(y, scroll)
		if first < last {
			start, end = min(start, first), max(end, last)
		}
	})
	if end == 0 {
		return count, count
	}
	return start, end
}

func (s Shelf) visible(y, scroll int) (int, int) {
	top := y + s.heading()
	a := max(0, (scroll-top)/s.pitch())
	b := min(s.rows(), (scroll+theme.Bottom-theme.MusicBrowseTop-top+s.pitch()-1)/s.pitch())
	return min(s.End, s.Start+a*s.Columns), min(s.End, s.Start+max(0, b)*s.Columns)
}

func (l Layout) Move(count, focus int, kind input.Kind) int {
	if focus < l.Nav {
		switch kind {
		case input.Left:
			return max(0, focus-1)
		case input.Right:
			return min(l.Nav-1, focus+1)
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
		index := focus - s.Start
		column := index % s.Columns
		switch kind {
		case input.Left:
			if column > 0 {
				return focus - 1
			}
		case input.Right:
			if column+1 < s.Columns {
				return min(s.End-1, focus+1)
			}
		case input.Up:
			if index >= s.Columns {
				return focus - s.Columns
			}
			if i > 0 {
				prev := l.Shelves[i-1]
				lastRow := prev.Start + (prev.rows()-1)*prev.Columns
				return min(prev.End-1, lastRow+min(column, prev.Columns-1))
			}
			if l.Nav > 0 {
				return 0
			}
		case input.Down:
			if s.Start+(index/s.Columns+1)*s.Columns < s.End {
				return min(s.End-1, focus+s.Columns)
			}
			if i+1 < len(l.Shelves) {
				next := l.Shelves[i+1]
				return min(next.End-1, next.Start+min(column, next.Columns-1))
			}
		}
		break
	}
	return focus
}
