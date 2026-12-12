package filmgallery

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
)

type Landing struct {
	ResumeEnd, NextEnd                                    int
	ResumeUnavailable, NextUnavailable, LatestUnavailable bool
	LatestLibrary                                         string
	ResumeEmpty                                           filmempty.State
}

type Cards uint8

const (
	Posters Cards = iota
	Landscape
	Rows
)

type Layout struct {
	Navigation, Active int
	NavFirst           int
	SideRail           bool
	GridFocus          int
	TabsOnly           bool
	EpisodeOrder       bool
	Cards              Cards
	Offset, Total      int
	Shelf              string
	Landing            *Landing
	Empty              *filmempty.State
	Results            *ResultGroups
}

func (l Layout) Columns() int {
	if l.SideRail && l.Cards == Posters {
		return theme.FilmRailPosterColumns
	}
	switch l.Cards {
	case Landscape:
		return theme.FilmResumeColumns
	case Rows:
		return 2
	default:
		return theme.FilmColumns
	}
}

func (l Layout) SearchIndex() int {
	if l.Navigation == 0 || l.TabsOnly {
		return -1
	}
	return l.Navigation - 1
}

func (l *Layout) FollowNav(focus int) {
	if l.SideRail {
		if focus >= l.Navigation {
			l.GridFocus = focus
		}
		if category := focus; category == l.SearchIndex() {
			return
		} else if category >= 0 && category < l.Navigation {
			l.NavFirst = min(l.NavFirst, category)
			l.NavFirst = max(l.NavFirst, category-theme.FilmRailRows+1)
		}
		return
	}
	tabs := l.Navigation
	if !l.TabsOnly {
		tabs--
	}
	if focus >= 0 && focus < tabs {
		l.NavFirst = focus / theme.FilmNavColumns * theme.FilmNavColumns
	}
}

func (l Layout) Visible(count, focus int) (start, end int) {
	if l.Landing != nil {
		return l.Navigation, count
	}
	if l.Results != nil {
		return l.Results.visible(focus)
	}
	if l.SideRail && focus < l.Navigation {
		focus = max(l.Navigation, min(count-1, l.GridFocus))
	}
	index := max(0, focus-l.Navigation)
	columns, rows := l.Columns(), 2
	if l.Cards == Rows {
		rows = theme.FilmListRows
	}
	first := index / columns
	if l.Cards == Rows {
		first = max(0, first-rows+1)
	}
	start = l.Navigation + first*columns
	return start, min(start+rows*columns, count)
}

func (l Layout) Move(count, focus int, key input.Kind) int {
	if count == 0 {
		return 0
	}
	columns := l.Columns()
	if l.SideRail {
		if focus < l.Navigation {
			return l.moveRail(count, focus, key)
		}
		firstRow := focus < l.Navigation+columns
		if l.Landing != nil {
			firstRow = focus < l.Landing.ResumeEnd || l.Landing.ResumeEnd == l.Navigation
		}
		if key == input.Up && firstRow {
			return l.SearchIndex()
		}
		if (key == input.Left && l.leftEdge(focus)) || key == input.Menu {
			return l.Active
		}
	}
	if focus < l.Navigation {
		switch key {
		case input.Left:
			if focus == l.SearchIndex() {
				return max(0, min(focus-1, l.NavFirst+theme.FilmNavColumns-1))
			}
			return max(0, focus-1)
		case input.Right:
			return min(l.Navigation-1, focus+1)
		case input.Down:
			if count > l.Navigation {
				limit := min(count, l.Navigation+columns)
				if l.Landing != nil && l.Landing.ResumeEnd > l.Navigation {
					limit = l.Landing.ResumeEnd
				}
				if l.TabsOnly {
					return l.Navigation
				}
				return min(limit-1, l.Navigation+focus%columns)
			}
		}
		return focus
	}
	if l.Landing != nil {
		return l.moveLanding(count, focus, key)
	}
	if l.Results != nil {
		return l.Results.move(focus, l.Navigation, key)
	}
	index := focus - l.Navigation
	switch key {
	case input.Left:
		if index%columns > 0 {
			return focus - 1
		}
	case input.Right:
		if l.EpisodeOrder || index%columns < columns-1 {
			return min(count-1, focus+1)
		}
	case input.Up:
		if index >= columns {
			return focus - columns
		}
		if l.Navigation > 0 && !l.SideRail {
			if l.TabsOnly && l.Active >= 0 {
				return l.Active
			}
			return min(l.Navigation-1, l.NavFirst+index)
		}
	case input.Down:
		if l.Navigation+(index/columns+1)*columns < count {
			return min(count-1, focus+columns)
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
		if l.SideRail {
			return focus
		}
		return min(l.Navigation-1, l.NavFirst+focus-first)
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

func (l Layout) moveRail(count, focus int, key input.Kind) int {
	search := l.SearchIndex()
	switch key {
	case input.Up:
		if focus == 0 {
			return search
		}
		if focus != search {
			return focus - 1
		}
	case input.Down:
		if focus == search {
			return 0
		}
		return min(search-1, focus+1)
	case input.Left:
		if focus == search {
			return l.Active
		}
	case input.Right, input.Menu:
		if count > l.Navigation {
			return min(count-1, max(l.Navigation, l.GridFocus))
		}
	}
	return focus
}

func (l Layout) leftEdge(focus int) bool {
	index := focus - l.Navigation
	if rows := l.Landing; rows != nil {
		return focus == l.Navigation || focus == rows.ResumeEnd
	}
	return index%l.Columns() == 0
}

func (l Landing) compactColumn(index int) int {
	if index < l.NextEnd {
		return index - l.ResumeEnd
	}
	return theme.FilmResumeColumns/2 + index - l.NextEnd
}
