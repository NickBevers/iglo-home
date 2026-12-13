package catalogsearch

import (
	"image"
	"slices"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

var resultsBounds = image.Rect(theme.SearchResultsLeft, theme.SearchResultsTop, theme.Right, theme.SearchResultsEnd)

type Group struct {
	Title   string
	Count   int
	Compact bool
}

type heading struct {
	title string
	y     int
}

type Layout struct {
	cards    []image.Rectangle
	headings []heading
	lines    [][]int
}

func NewLayout(groups []Group) Layout {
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
		for remaining := group.Count; remaining > 0; remaining -= 2 {
			line := []int{len(layout.cards)}
			layout.cards = append(layout.cards, image.Rect(resultsBounds.Min.X, y, resultsBounds.Min.X+w, y+h))
			if remaining > 1 {
				line = append(line, len(layout.cards))
				layout.cards = append(layout.cards, image.Rect(resultsBounds.Max.X-w, y, resultsBounds.Max.X, y+h))
			}
			layout.lines = append(layout.lines, line)
			y += h + theme.SearchCardGap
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

func (l Layout) scroll(focus int) int {
	if len(l.cards) == 0 {
		return 0
	}
	focus = max(focus, 0)
	return max(0, l.cards[focus].Max.Y-resultsBounds.Max.Y)
}

func (l Layout) Visible(focus int) (start, end int) {
	scroll := l.scroll(focus)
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
