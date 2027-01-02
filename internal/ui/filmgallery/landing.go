package filmgallery

import (
	"image"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
)

var shelfTitles = [3]string{"Continue watching", "Next up", "Recently added"}

func (l Layout) failed() [3]bool {
	return [3]bool{l.Landing.ResumeUnavailable, l.Landing.NextUnavailable, l.Landing.LatestUnavailable}
}

// gone says that a shelf failed and has nothing to show. The line says so.
func (l Layout) gone(shelves [4]int, shelf int) bool {
	return l.failed()[shelf] && shelves[shelf] == shelves[shelf+1]
}

func failure(failed [3]bool) string {
	var names []string
	for i, name := range shelfTitles {
		if failed[i] {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	list := names[len(names)-1]
	if len(names) > 1 {
		list = strings.Join(names[:len(names)-1], ", ") + " and " + list
	}
	return "Could not load " + list + ". Open a category to try again."
}

func shelfHeight(shelves [4]int, shelf int) int {
	if shelves[shelf] == shelves[shelf+1] {
		return theme.FilmShelfEmpty
	}
	return theme.FilmShelfCards + theme.FilmWideHeight
}

// shows says that a shelf has enough room to be on screen. A next shelf that
// would only show the top of its heading is left out.
func (l Layout) shows(count, shelf, top int) bool {
	shelves := l.landingShelves(count)
	need := theme.FilmShelfEmpty
	if shelves[shelf] != shelves[shelf+1] {
		need = theme.FilmShelfCards + theme.FilmPeek
	}
	return l.shelfY(count, shelf, top)+need <= theme.FilmShelfBottom
}

// topShelf is the first shelf on screen. It is the one of the selection, or one
// above it that still leaves it complete.
func (l Layout) topShelf(count, focus int) int {
	if focus < l.Navigation {
		focus = l.GridFocus
	}
	if focus < l.Navigation || focus >= count {
		return 0
	}
	shelves := l.landingShelves(count)
	top := l.Landing.row(focus)
	used := shelfHeight(shelves, top)
	// Under the last titles, the shelves that say why they are empty stay too.
	if shelves[top+1] >= count {
		for below := top + 1; below < len(shelves)-1; below++ {
			if !l.gone(shelves, below) {
				used += theme.FilmShelfGap + shelfHeight(shelves, below)
			}
		}
	}
	for top > 0 {
		if !l.gone(shelves, top-1) {
			used += shelfHeight(shelves, top-1) + theme.FilmShelfGap
			if used+ringReach > theme.FilmShelfBottom-theme.FilmShelvesTop {
				break
			}
		}
		top--
	}
	return top
}

func (l Layout) shelfY(count, shelf, top int) int {
	shelves := l.landingShelves(count)
	y := theme.FilmShelvesTop
	for i := top; i < shelf; i++ {
		if !l.gone(shelves, i) {
			y += shelfHeight(shelves, i) + theme.FilmShelfGap
		}
	}
	return y
}

// landingBox is empty for a card of a shelf above the screen.
func (l Layout) landingBox(count, index, top int) image.Rectangle {
	shelf := l.Landing.row(index)
	if shelf < top || !l.shows(count, shelf, top) {
		return image.Rectangle{}
	}
	x := theme.Left + (index-l.landingShelves(count)[shelf])*(theme.FilmWideWidth+theme.FilmWideGap)
	y := l.shelfY(count, shelf, top) + theme.FilmShelfCards
	return image.Rect(x, y, x+theme.FilmWideWidth, y+theme.FilmWideHeight)
}

func (s *Screen) drawLanding(dst *image.RGBA, page browser.Page, layout Layout, focus int) {
	rows, count := layout.Landing, len(page.Rows)
	shelves := layout.landingShelves(count)
	empty := [3]filmempty.State{rows.ResumeEmpty, {Title: "No next episodes"}, {Title: "No recently added titles"}}
	if empty[0].Title == "" {
		empty[0].Title = "Nothing in Continue watching"
	}
	part := dst.SubImage(shelfArea()).(*image.RGBA)
	line := failure(layout.failed())
	for i := s.shown.top; i < 3; i++ {
		if layout.gone(shelves, i) || !layout.shows(count, i, s.shown.top) {
			continue
		}
		y := layout.shelfY(count, i, s.shown.top)
		s.hero.Heading(part, image.Pt(theme.Left, y+theme.FilmShelfHeading), shelfTitles[i])
		if line != "" {
			// It stands beside the first heading and takes no room of its own.
			x := theme.Right - s.fonts.Width(theme.MinText, line)
			s.fonts.Draw(part, image.Pt(x, y+theme.FilmShelfHeading), theme.MinText, theme.Pending, line)
			line = ""
		}
		if shelves[i] != shelves[i+1] {
			continue
		}
		state := empty[i]
		text := state.Title
		if state.Body != "" {
			text += ". " + state.Body
		}
		s.regular(part, image.Pt(theme.Left, y+theme.FilmShelfHeading+theme.FilmEmptyLine-4), theme.Right-theme.Left, theme.EventMuted, text)
	}
	if line != "" { // every shelf failed
		s.regular(part, image.Pt(theme.Left, theme.FilmShelvesTop+theme.FilmShelfHeading), theme.Right-theme.Left, theme.Pending, line)
	}
	for i := shelves[0]; i < shelves[3]; i++ {
		s.drawCard(dst, page, layout, i, shelves[0], i == focus)
	}
}
