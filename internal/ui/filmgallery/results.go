package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

// ResultGroup identifies a contiguous block of real search entries in the
// catalogue. A heading has no entry of its own and never receives focus.
type ResultGroup struct {
	Title      string
	Start, End int
}

type resultRow struct {
	first, end, top int
	heading         string
}

type ResultGroups struct {
	rows []resultRow
}

func NewResultGroups(groups []ResultGroup) *ResultGroups {
	result := &ResultGroups{}
	top := 0
	for _, group := range groups {
		for first := group.Start; first < group.End; first += 2 {
			row := resultRow{first: first, end: min(group.End, first+2), top: top}
			if first == group.Start {
				row.heading = group.Title
			}
			result.rows = append(result.rows, row)
			top = row.cardTop() + theme.FilmResultCardHeight + theme.FilmGap
		}
	}
	return result
}

func (r resultRow) cardTop() int {
	if r.heading != "" {
		return r.top + theme.FilmResultHeadingHeight
	}
	return r.top
}

func (g *ResultGroups) rowAt(index int) int {
	for i, row := range g.rows {
		if index < row.end {
			return i
		}
	}
	return len(g.rows) - 1
}

func (g *ResultGroups) visible(previous, focus int) (start, end int) {
	row := g.rowAt(focus)
	first := viewport.Reveal(g.rowAt(previous), row, row+1, theme.FilmResultRowsPerView, len(g.rows))
	last := min(len(g.rows)-1, first+theme.FilmResultRowsPerView-1)
	return g.rows[first].first, g.rows[last].end
}

func (g *ResultGroups) move(focus, navigation int, direction input.Kind) int {
	i := g.rowAt(focus)
	row := g.rows[i]
	column := focus - row.first
	switch direction {
	case input.Left:
		return max(row.first, focus-1)
	case input.Right:
		return min(row.end-1, focus+1)
	case input.Up:
		if i == 0 && navigation > 0 {
			return navigation - 1
		}
		i = max(0, i-1)
	case input.Down:
		i = min(len(g.rows)-1, i+1)
	}
	destination := g.rows[i]
	return min(destination.end-1, destination.first+column)
}

func (s *Screen) drawResultHeadings(dst *image.RGBA, groups *ResultGroups, first, end int) {
	start := groups.rowAt(first)
	base := theme.FilmGridTop + theme.MinText - groups.rows[start].top
	for _, row := range groups.rows[start : groups.rowAt(end-1)+1] {
		if row.heading == "" {
			continue
		}
		s.bold.Draw(dst, image.Pt(theme.Left, base+row.top+theme.FilmLabelSize),
			theme.FilmLabelSize, theme.Text, row.heading)
	}
}

func resultBox(groups *ResultGroups, index, first int) image.Rectangle {
	row := groups.rows[groups.rowAt(index)]
	origin := groups.rows[groups.rowAt(first)].top
	width := (theme.Right - theme.Left - theme.FilmGap) / 2
	x := theme.Left + (index-row.first)*(width+theme.FilmGap)
	y := theme.FilmGridTop + theme.MinText + row.cardTop() - origin
	return image.Rect(x, y, x+width, y+theme.FilmResultCardHeight)
}

func (l Layout) HasResultCount() bool {
	return l.Results != nil && l.Total > 0
}
