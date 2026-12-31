package gamehome

import (
	"image"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// ByLetter says that the list is long enough to go through by letter.
func (s *State) ByLetter() bool {
	count, _ := s.loaded(Games)
	return count > 0 && max(count, s.Total) > theme.GameLetterGames
}

// letter is what the list sorts a game under. The service sorts by the whole
// title in lower case.
func (s *State) letter(i int) string {
	first, _ := utf8.DecodeRuneInString(strings.ToUpper(s.Rows[Games][i].Title))
	if !unicode.IsLetter(first) {
		return "#"
	}
	return string(first)
}

// NextLetter goes to the first game of the next letter, or up to the first one
// of this letter and then of the letter before. Past the last letter that has
// loaded it goes to the end, where the list asks for more.
func (s *State) NextLetter(p Place, down bool) (next Place, letter string) {
	last, _ := s.loaded(Games)
	if last--; last < 0 {
		return p, ""
	}
	at := min(p.at[Games], last)
	here := s.letter(at)
	start := func(at int) int {
		for at > 0 && s.letter(at-1) == s.letter(at) {
			at--
		}
		return at
	}
	switch {
	case down:
		for at < last && s.letter(at) == here {
			at++
		}
	case start(at) < at:
		at = start(at)
	default:
		at = start(max(0, at-1))
	}
	first, _ := s.Range(p)
	return s.Select(p, first+at), s.letter(at)
}

var letterArea = image.Rect(theme.GameLetterLeft, theme.GameLetterTop, theme.GameLetterLeft+theme.GameLetterWidth, theme.GameLetterTop+theme.GameLetterHeight)

// shownLetter is what stays on top of the scene.
type shownLetter struct {
	text string
	edge color.RGBA
}

func (s *Screen) drawLetter(dst *image.RGBA, view *View) {
	s.letter = shownLetter{view.Letter, view.accent()}
	s.writeLetter(dst)
}

func (s *Screen) writeLetter(dst *image.RGBA) {
	if s.letter.text == "" {
		return
	}
	paint.Outlined(dst, letterArea, theme.GameLetterRadius, theme.EventCardBorder, s.letter.edge, theme.EventInk)
	middle := (letterArea.Min.Y + letterArea.Max.Y) / 2
	at := image.Pt((letterArea.Min.X+letterArea.Max.X-s.hero.Bold.Width(theme.GameLetterSize, s.letter.text))/2, s.hero.Bold.CenteredBaseline(theme.GameLetterSize, middle, "R"))
	s.hero.Bold.Draw(dst, at, theme.GameLetterSize, theme.Text, s.letter.text)
}
