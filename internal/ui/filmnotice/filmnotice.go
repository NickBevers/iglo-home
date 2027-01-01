// Package filmnotice draws a page of Films and series that has no titles to
// show: it loads, it did not load, or it only has something to say.
package filmnotice

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/backdrop"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
)

type State struct {
	Section, Title string
	Headline, Text string
	Failed         bool
	Button         string // empty when there is nothing to do
	Header         bool   // a button of the header has the keys
}

type Screen struct {
	backdrop.Page
	stencil gamescene.Stencil
}

func New(stills *gamescene.Stills) (*Screen, error) {
	page, err := backdrop.New(stills)
	if err != nil {
		return nil, err
	}
	return &Screen{Page: page}, nil
}

func (s *Screen) Draw(dst *image.RGBA, state State) image.Rectangle {
	path := []string{state.Section}
	if state.Title != state.Section && state.Title != "" {
		path = append(path, state.Title)
	}
	s.Open(dst, []image.Rectangle{image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, theme.HintTop)}, path...)
	s.Hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), backdrop.Accent(), state.Section)
	size, lead, lines := s.Hero.Title(state.Title, theme.FilmEmptyTitles, 2)
	y := theme.FilmNoticeTitle
	for _, line := range lines {
		s.Hero.Bold.Draw(dst, image.Pt(theme.Left, y), size, theme.Text, line)
		y += lead
	}
	ink := theme.Text
	if state.Failed {
		ink = theme.Pending
	}
	s.Hero.Problem(dst, theme.FilmNoticeText, ink, state.Headline, state.Text)
	keys := []hints.Hint{{Key: "Back", Action: "Return"}}
	if state.Button != "" {
		_, middle, ink := s.Hero.Button(dst, image.Pt(theme.Left, theme.FilmNoticeButton), backdrop.Accent(), !state.Header, state.Button)
		s.stencil.Draw(dst, dst.Rect, gamescene.ArrowIcon, middle, theme.EventActionIcon, 0, ink, ink)
		keys = []hints.Hint{{Key: "OK", Action: state.Button}, keys[0]}
	}
	if state.Header {
		keys = []hints.Hint{{Key: "Left and Right", Action: "Buttons"}, {Key: "OK", Action: "Open"}, {Key: "Down or Back", Action: "Return"}}
	}
	hints.DrawOn(dst, s.Hero.Regular, theme.EventInk, keys)
	return dst.Bounds()
}
