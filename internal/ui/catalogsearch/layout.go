package catalogsearch

import (
	"image"
	"slices"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

var resultsBounds = image.Rect(theme.SearchResultsLeft, theme.SearchResultsTop, theme.Right, theme.SearchResultsEnd)

type Group struct {
	Title   string
	Count   int
	Compact bool
	Wide    bool
}

type heading struct {
	title string
	y     int
}

type Layout struct {
	ScrollY  int
	cards    []image.Rectangle
	headings []heading
	lines    [][]int
	titles   [][]string
	wide     []bool
}

func NewLayout(groups []Group) Layout {
	return newLayout(groups, nil)
}

func newLayout(groups []Group, gameTitle func(int, int) ([]string, int)) Layout {
	layout := Layout{}
	y := resultsBounds.Min.Y
	w := (resultsBounds.Dx() - theme.SearchCardGap) / 2
	for _, group := range groups {
		if group.Count == 0 {
			continue
		}
		if group.Title != "" {
			layout.headings = append(layout.headings, heading{group.Title, y})
			y += theme.SearchGroupHeight
		}
		h := theme.SearchCardHeight
		if group.Compact {
			h = theme.SearchEpisodeHeight
		}
		columns, width := 2, w
		if group.Wide {
			columns, width = 1, resultsBounds.Dx()
		}
		for remaining := group.Count; remaining > 0; remaining -= columns {
			var line []int
			rowHeight := h
			for column := range min(columns, remaining) {
				index := len(layout.cards)
				x := resultsBounds.Min.X + column*(width+theme.SearchCardGap)
				var title []string
				if group.Wide && gameTitle != nil {
					var titleHeight int
					title, titleHeight = gameTitle(index, width)
					rowHeight = max(rowHeight, titleHeight)
				}
				layout.titles = append(layout.titles, title)
				layout.cards = append(layout.cards, image.Rect(x, y, x+width, y+rowHeight))
				line = append(line, index)
			}
			layout.lines = append(layout.lines, line)
			layout.wide = append(layout.wide, group.Wide)
			y += rowHeight + theme.SearchCardGap
		}
		y += theme.SearchGroupGap
	}
	return layout
}

// Move returns -1 when Left crosses from results to the keyboard.
func (l Layout) Move(index int, kind input.Kind) int {
	for line, items := range l.lines {
		column := slices.Index(items, index)
		if column < 0 {
			continue
		}
		switch kind {
		case input.Left:
			if column == 0 {
				return -1
			}
			return items[column-1]
		case input.Right:
			if l.wide[line] && line+1 < len(l.lines) {
				return l.lines[line+1][0]
			}
			return items[min(column+1, len(items)-1)]
		case input.Up:
			if line > 0 {
				return l.lines[line-1][min(column, len(l.lines[line-1])-1)]
			}
		case input.Down:
			if line+1 < len(l.lines) {
				return l.lines[line+1][min(column, len(l.lines[line+1])-1)]
			}
		}
		break
	}
	return index
}

func (l Layout) Scroll(focus int) int {
	if len(l.cards) == 0 {
		return 0
	}
	card := l.cards[max(0, focus)]
	top := card.Min.Y - resultsBounds.Min.Y
	if top < l.ScrollY {
		for _, heading := range l.headings {
			if heading.y+theme.SearchGroupHeight == card.Min.Y {
				top -= theme.SearchGroupHeight
				break
			}
		}
	}
	total := l.cards[len(l.cards)-1].Max.Y - resultsBounds.Min.Y
	return viewport.Reveal(l.ScrollY, top, card.Max.Y-resultsBounds.Min.Y, resultsBounds.Dy(), total)
}

func (l Layout) Visible(focus int) (start, end int) {
	scroll := l.Scroll(focus)
	for i, card := range l.cards {
		if card.Max.Y > resultsBounds.Min.Y+scroll {
			start = i
			break
		}
	}
	end = start
	for end < len(l.cards) && l.cards[end].Min.Y < resultsBounds.Max.Y+scroll {
		end++
	}
	return start, end
}
