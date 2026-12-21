package filmgallery

import (
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

type Landing struct {
	ResumeEnd, NextEnd                                    int
	ResumeUnavailable, NextUnavailable, LatestUnavailable bool
	ResumeEmpty                                           filmempty.State
}

type Cards uint8

const (
	Posters Cards = iota
	Landscape
	Squares
	Rows
	Consoles
)

type Layout struct {
	Navigation, Active int
	NavFirst           int
	SideRail           bool
	HeaderSearch       bool
	GridFocus          int
	GridFirst          int
	TabsOnly           bool
	EpisodeOrder       bool
	Cards              Cards
	Offset, Total      int
	Shelf              string
	Landing            *Landing
	Series             *Series
	Empty              *filmempty.State
	Results            *ResultGroups
}

func (l Layout) Columns() int {
	if l.Series != nil {
		return 1
	}
	if l.SideRail && l.Cards == Posters {
		return theme.FilmRailPosterColumns
	}
	switch l.Cards {
	case Landscape:
		return theme.FilmResumeColumns
	case Rows:
		return 2
	case Consoles:
		return theme.GameConsoleColumns
	default:
		return theme.FilmColumns
	}
}

func (l Layout) HasHeaderSearch() bool {
	return l.SideRail || l.HeaderSearch
}

func (l Layout) SearchIndex() int {
	if l.Navigation == 0 || l.TabsOnly {
		return -1
	}
	return l.Navigation - 1
}

func (l *Layout) FollowNav(focus int) {
	if l.Series != nil {
		if focus >= l.Navigation+l.Series.ActionCount {
			l.GridFocus = focus
		}
		if focus >= 0 && focus < l.Navigation {
			l.NavFirst = focus / theme.FilmSeriesNavCount * theme.FilmSeriesNavCount
		}
		return
	}
	if l.HeaderSearch && focus >= l.Navigation {
		l.GridFocus = focus
	}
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
	if l.Series != nil {
		first := l.Navigation + l.Series.ActionCount
		if focus < first {
			focus = l.GridFocus
		}
		row := focus - first
		start = first + viewport.Reveal(l.GridFirst-first, row, row+1, theme.FilmSeriesRows, count-first)
		return start, min(start+theme.FilmSeriesRows, count)
	}
	if l.Landing != nil {
		return l.Navigation, count
	}
	if l.Results != nil {
		return l.Results.visible(l.GridFirst, focus)
	}
	if l.HasHeaderSearch() && focus < l.Navigation {
		focus = max(l.Navigation, min(count-1, l.GridFocus))
	}
	index := max(0, focus-l.Navigation)
	columns, rows := l.Columns(), 2
	if l.Cards == Consoles {
		first := viewport.Reveal(l.GridFirst-l.Navigation, index, index+1, columns, count-l.Navigation)
		start = l.Navigation + first
		return start, min(start+columns, count)
	}
	if l.Cards == Rows {
		rows = theme.FilmListRows
	}
	// A second poster row can peek into view. Only complete cards can take focus.
	complete := min(rows, (l.scrollBounds().Dy()+theme.FilmGap)/(l.cardHeight()+theme.FilmGap))
	row := index / columns
	total := (count - l.Navigation + columns - 1) / columns
	first := viewport.Reveal((l.GridFirst-l.Navigation)/columns, row, row+1, complete, total)
	start = l.Navigation + first*columns
	return start, min(start+rows*columns, count)
}

func (l Layout) Move(count, focus int, key input.Kind) int {
	if count == 0 {
		return 0
	}
	if l.Series != nil {
		return l.moveSeries(count, focus, key)
	}
	columns := l.Columns()
	if l.HeaderSearch {
		search := l.SearchIndex()
		switch {
		case key == input.Up && focus != search && focus < l.Navigation+columns:
			return search
		case key == input.Down && focus == search && count > l.Navigation:
			return max(l.Navigation, min(count-1, l.GridFocus))
		}
	}
	if l.SideRail {
		if focus < l.Navigation {
			return l.moveRail(count, focus, key)
		}
		firstRow := focus < l.Navigation+columns
		if l.Landing != nil {
			shelves := l.landingShelves(count)
			for i := 0; i < len(shelves)-1; i++ {
				if shelves[i] < shelves[i+1] {
					firstRow = focus < shelves[i+1]
					break
				}
			}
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
	if l.Cards == Consoles {
		switch key {
		case input.Up:
			return l.SearchIndex()
		case input.Left:
			return max(l.Navigation, focus-1)
		case input.Right:
			return min(count-1, focus+1)
		}
		return focus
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
	shelves := l.landingShelves(count)
	row := l.Landing.row(focus)
	first, end := shelves[row], shelves[row+1]
	switch key {
	case input.Left:
		return max(first, focus-1)
	case input.Right:
		return min(end-1, focus+1)
	case input.Up:
		if target := adjacentShelf(shelves, row, focus-first, -1); target >= 0 {
			return target
		}
		if !l.SideRail {
			return min(l.Navigation-1, l.NavFirst+focus-first)
		}
	case input.Down:
		if target := adjacentShelf(shelves, row, focus-first, 1); target >= 0 {
			return target
		}
	}
	return focus
}

func (l Layout) landingShelves(count int) [4]int {
	return [4]int{l.Navigation, l.Landing.ResumeEnd, l.Landing.NextEnd, count}
}

func adjacentShelf(shelves [4]int, row, column, step int) int {
	for next := row + step; next >= 0 && next < len(shelves)-1; next += step {
		if shelves[next] < shelves[next+1] {
			return min(shelves[next]+column, shelves[next+1]-1)
		}
	}
	return -1
}

func (l Landing) row(index int) int {
	switch {
	case index < l.ResumeEnd:
		return 0
	case index < l.NextEnd:
		return 1
	default:
		return 2
	}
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
		return focus == l.Navigation || focus == rows.ResumeEnd || focus == rows.NextEnd
	}
	return index%l.Columns() == 0
}
