package filmgallery

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

type Landing struct {
	ResumeEnd, NextEnd                                    int
	ResumeUnavailable, NextUnavailable, LatestUnavailable bool
	LatestLibrary                                         string
}

type Layout struct {
	Navigation, Active int
	Offset, Total      int
	Shelf              string
	Landing            *Landing
}

func (l Layout) Visible(count, focus int) (start, end int) {
	if l.Landing != nil {
		return l.Navigation, count
	}
	index := max(0, focus-l.Navigation)
	start = l.Navigation + index/theme.FilmColumns*theme.FilmColumns
	return start, min(start+2*theme.FilmColumns, count)
}

func (l Layout) Move(count, focus int, key input.Kind) int {
	if count == 0 {
		return 0
	}
	if focus < l.Navigation {
		switch key {
		case input.Left:
			return max(0, focus-1)
		case input.Right:
			return min(l.Navigation-1, focus+1)
		case input.Down:
			if count > l.Navigation {
				limit := min(count, l.Navigation+theme.FilmColumns)
				if l.Landing != nil && l.Landing.ResumeEnd > l.Navigation {
					limit = l.Landing.ResumeEnd
				}
				return min(limit-1, l.Navigation+focus%theme.FilmColumns)
			}
		}
		return focus
	}
	if l.Landing != nil {
		return l.moveLanding(count, focus, key)
	}
	index := focus - l.Navigation
	switch key {
	case input.Left:
		if index%theme.FilmColumns > 0 {
			return focus - 1
		}
	case input.Right:
		if index%theme.FilmColumns < theme.FilmColumns-1 {
			return min(count-1, focus+1)
		}
	case input.Up:
		if index >= theme.FilmColumns {
			return focus - theme.FilmColumns
		}
		if l.Navigation > 0 {
			return min(l.Navigation-1, index)
		}
	case input.Down:
		if l.Navigation+(index/theme.FilmColumns+1)*theme.FilmColumns < count {
			return min(count-1, focus+theme.FilmColumns)
		}
	}
	return focus
}

func (l Layout) moveLanding(count, focus int, key input.Kind) int {
	rows := l.Landing
	first, end := l.Navigation, rows.ResumeEnd
	if focus >= rows.ResumeEnd {
		first, end = rows.ResumeEnd, count
	}
	switch key {
	case input.Left:
		return max(first, focus-1)
	case input.Right:
		return min(end-1, focus+1)
	case input.Up:
		if first == rows.ResumeEnd && rows.ResumeEnd > l.Navigation {
			return min(rows.ResumeEnd-1, l.Navigation+rows.compactColumn(focus))
		}
		return min(l.Navigation-1, focus-first)
	case input.Down:
		if focus < rows.ResumeEnd && rows.ResumeEnd < count {
			col := focus - l.Navigation
			if col < theme.FilmResumeColumns/2 && rows.NextEnd > rows.ResumeEnd {
				return min(rows.NextEnd-1, rows.ResumeEnd+col)
			}
			if rows.NextEnd < count {
				return min(count-1, rows.NextEnd+max(0, col-theme.FilmResumeColumns/2))
			}
			return rows.NextEnd - 1
		}
	}
	return focus
}

func (l Landing) compactColumn(index int) int {
	if index < l.NextEnd {
		return index - l.ResumeEnd
	}
	return theme.FilmResumeColumns/2 + index - l.NextEnd
}
