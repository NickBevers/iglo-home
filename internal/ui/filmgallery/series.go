package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

// Series makes a layout the page of one series: its buttons, then its seasons,
// then its episodes side by side. Entries come as seasons, buttons, episodes.
type Series struct {
	Poster, Backdrop string // artwork keys
	Metadata         []string
	Overview         string
	EpisodeOverviews []string // by episode, empty where it has none
	ActionCount      int
	Page             *SeriesPage // set before the first draw
}

func (l Layout) moveSeries(count, focus int, key input.Kind) int {
	first := l.Navigation + l.Series.ActionCount
	episode := func() int { return max(first, min(count-1, l.GridFocus)) }
	switch {
	case focus < l.Navigation:
		switch key {
		case input.Left:
			return max(0, focus-1)
		case input.Right:
			return min(focus+1, l.Navigation-1)
		case input.Up:
			if l.Series.ActionCount > 0 {
				return l.Navigation
			}
		case input.Down:
			if count > first {
				return episode()
			}
		}
	case focus < first:
		switch key {
		case input.Left:
			return max(l.Navigation, focus-1)
		case input.Right:
			return min(first-1, focus+1)
		case input.Down:
			if l.Navigation > 0 {
				return l.Active
			}
			if count > first {
				return episode()
			}
		}
	default:
		switch key {
		case input.Left:
			return max(first, focus-1)
		case input.Right:
			return min(count-1, focus+1)
		case input.Up:
			if l.Navigation > 0 {
				return l.Active
			}
			if l.Series.ActionCount > 0 {
				return l.Navigation
			}
		}
	}
	return focus
}

func (s *Screen) drawSeries(dst *image.RGBA, page browser.Page, layout Layout, focus int) []image.Rectangle {
	return []image.Rectangle{layout.Series.Page.Draw(dst, page, layout, focus)}
}

func (s *Screen) drawSeriesFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	return layout.Series.Page.Update(dst, page, layout, focus)
}
