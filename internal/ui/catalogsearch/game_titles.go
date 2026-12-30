package catalogsearch

import (
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

// Layout measures full-width results once, keeping navigation and painting
// on the same variable-height rows.
func (s *Screen) Layout(groups []Group, rows []browser.Row) Layout {
	if s == nil {
		return NewLayout(groups)
	}
	return newLayout(groups, func(index, width int) ([]string, int) {
		row := rows[index]
		width -= 2 * theme.FilmTileInset
		if row.Kind != "" || row.ArtKey != "" {
			width -= theme.SearchSquareArt + theme.SearchCardGap
		}
		lines := s.wrapGameTitle(row.Title, width)
		return lines, gameTitleHeight(row, len(lines)) + 2*theme.FilmTileInset
	})
}

func gameTitleHeight(row browser.Row, lines int) int {
	height := lines * theme.SearchGameTitleLine
	if row.Detail != "" {
		height += theme.SearchGameTitleLine
	}
	return height
}

func (s *Screen) wrapGameTitle(title string, width int) []string {
	var lines []string
	for _, line := range s.bold.Wrap(theme.StatusSize, width, title) {
		if s.bold.Width(theme.StatusSize, line) <= width {
			lines = append(lines, line)
			continue
		}
		var part strings.Builder
		for _, r := range line {
			if part.Len() > 0 && s.bold.Width(theme.StatusSize, part.String()+string(r)) > width {
				lines = append(lines, part.String())
				part.Reset()
			}
			part.WriteRune(r)
		}
		lines = append(lines, part.String())
	}
	return lines
}
