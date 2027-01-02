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
)

type Layout struct {
	Navigation, Active int
	NavFirst           int
	Pills              bool // a row of lists above the shelf, and Search in the header
	GridFocus          int
	GridFirst          int
	TabsOnly           bool
	Cards              Cards
	Offset, Total      int
	Shelf              string
	Landing            *Landing
	Series             *Series
	Empty              *filmempty.State
}

func (l Layout) Columns() int {
	if l.Series != nil {
		return 1
	}
	switch l.Cards {
	case Landscape:
		return theme.FilmResumeColumns
	default:
		return theme.FilmPosterColumns
	}
}

func (l Layout) HasHeaderSearch() bool {
	return l.Pills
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
	if l.Pills && focus >= l.Navigation {
		l.GridFocus = focus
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
	if focus < l.Navigation {
		focus = max(l.Navigation, min(count-1, l.GridFocus))
	}
	index := max(0, focus-l.Navigation)
	columns := l.Columns()
	// The line below looks out. Only complete cards can take focus.
	complete := l.completeRows()
	row := index / columns
	total := (count - l.Navigation + columns - 1) / columns
	first := viewport.Reveal((l.GridFirst-l.Navigation)/columns, row, row+1, complete, total)
	start = l.Navigation + first*columns
	lines := complete
	if l.gridTop()+complete*(l.cardHeight()+theme.FilmRowGap) < theme.FilmShelfBottom {
		lines++
	}
	return start, min(start+lines*columns, count)
}

func (l Layout) completeRows() int {
	return max(1, (theme.FilmShelfBottom-l.gridTop()+theme.FilmRowGap)/(l.cardHeight()+theme.FilmRowGap))
}

func (l Layout) Move(count, focus int, key input.Kind) int {
	if count == 0 {
		return 0
	}
	if l.Series != nil {
		return l.moveSeries(count, focus, key)
	}
	columns := l.Columns()
	if l.Pills {
		if focus < l.Navigation {
			return l.movePills(count, focus, key)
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
		// Back leads to the open list, as in the list of a console.
		if key == input.Up && firstRow || key == input.Back {
			return l.Active
		}
	}
	if focus < l.Navigation {
		switch key {
		case input.Left:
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
	index := focus - l.Navigation
	switch key {
	case input.Left:
		if index%columns > 0 {
			return focus - 1
		}
	case input.Right:
		if index%columns < columns-1 {
			return min(count-1, focus+1)
		}
	case input.Up:
		if index >= columns {
			return focus - columns
		}
		if l.Navigation > 0 {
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

// movePills moves between the names and Search. Down goes back to where the
// viewer was in the shelf.
func (l Layout) movePills(count, focus int, key input.Kind) int {
	search := l.SearchIndex()
	if focus == search {
		if key == input.Down || key == input.Left {
			return max(0, l.Active)
		}
		return focus
	}
	switch key {
	case input.Left:
		return max(0, focus-1)
	case input.Right:
		return min(search-1, focus+1)
	case input.Up:
		return search
	case input.Down:
		if count > l.Navigation {
			return min(count-1, max(l.Navigation, l.GridFocus))
		}
	}
	return focus
}
