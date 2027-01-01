// Package filmpairing draws the Films and series sign-in screen.
package filmpairing

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/backdrop"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

type State struct {
	Title, Address, CodeLabel, Code, Instructions string
}

// View is a sign-in as it is on screen. Focus is -1 while the header has the keys.
type View struct {
	State
	Section, Notice string
	Focus           int
}

var buttons = [...]string{"Check approval", "Get a new code"}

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

func card() image.Rectangle {
	return image.Rect(theme.PairingCardLeft, theme.PairingCardTop, theme.Right, theme.PairingCardBottom)
}

func (s *Screen) Draw(dst *image.RGBA, view View) image.Rectangle {
	path := []string{view.Section}
	if view.Title != view.Section && view.Title != "" {
		path = append(path, view.Title)
	}
	left := image.Rect(0, 0, theme.Left+theme.EventTextWidth, theme.HintTop)
	s.Open(dst, []image.Rectangle{left, card()}, path...)
	s.Hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), backdrop.Accent(), "Sign in")
	size, lead, lines := s.Hero.Title("Approve on your phone or computer", theme.FilmEmptyTitles, 2)
	y := theme.FilmNoticeTitle
	for _, line := range lines {
		s.Hero.Bold.Draw(dst, image.Pt(theme.Left, y), size, theme.Text, line)
		y += lead
	}
	for i, line := range hero.Wrap(s.Hero.Regular, theme.GameProblemTextSize, theme.EventTextWidth, 4, view.Instructions) {
		s.Hero.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GameProblemTextLead), theme.GameProblemTextSize, theme.EventNote, line)
	}
	s.drawCode(dst, view)
	s.drawButtons(dst, view.Focus)
	s.drawHints(dst, view.Focus)
	return dst.Bounds()
}

// drawCode shows what has to be typed, and where.
func (s *Screen) drawCode(dst *image.RGBA, view View) {
	box := card()
	paint.Outlined(dst, box, theme.EventCardRadius, 1, theme.EventCardEdge, theme.EventCard)
	inner := box.Inset(theme.PairingInset)
	middle := (box.Min.X + box.Max.X) / 2
	y := inner.Min.Y
	centred := func(bold bool, size int, ink string, value string) {
		face := s.Hero.Regular
		if bold {
			face = s.Hero.Bold
		}
		colour := theme.EventMuted
		switch ink {
		case "text":
			colour = theme.Text
		case "accent":
			colour = backdrop.Accent()
		case "ready":
			colour = theme.Ready
		case "problem":
			colour = theme.Pending
		}
		for _, line := range hero.Wrap(face, size, inner.Dx(), 2, value) {
			y += size
			face.Draw(dst, image.Pt(middle-face.Width(size, line)/2, y), size, colour, line)
			y += theme.PairingLeading
		}
		y += theme.PairingGap
	}
	centred(false, theme.GameProblemTextSize, "", "Open this address")
	y -= theme.PairingGap - theme.PairingTextGap
	centred(true, theme.PairingAddressSize, "text", view.Address)
	centred(false, theme.GameProblemTextSize, "", view.CodeLabel)
	y -= theme.PairingGap - theme.PairingTextGap
	code := view.Code
	if r := []rune(code); len(r) == 6 {
		code = string(r[:3]) + " " + string(r[3:])
	}
	centred(true, theme.PairingCodeSize, "accent", code)
	if view.Notice != "" {
		centred(false, theme.MinText, "problem", view.Notice)
	} else {
		centred(false, theme.MinText, "ready", "Waiting for approval")
	}
}

func buttonAt(i int) image.Point {
	return image.Pt(theme.Left, theme.PairingButtonsTop+i*(theme.EventActionHeight+theme.PairingTextGap))
}

func (s *Screen) drawButtons(dst *image.RGBA, focus int) (damage image.Rectangle) {
	for i, label := range buttons {
		area, middle, ink := s.Hero.Button(dst, buttonAt(i), backdrop.Accent(), focus == i, label)
		s.stencil.Draw(dst, dst.Rect, gamescene.ArrowIcon, middle, theme.EventActionIcon, 0, ink, ink)
		damage = damage.Union(area)
	}
	return damage
}

func (s *Screen) drawHints(dst *image.RGBA, focus int) image.Rectangle {
	keys := []hints.Hint{{Key: "Up and Down", Action: "Choose"}, {Key: "OK", Action: "Select"}, {Key: "Back", Action: "Return"}}
	if focus < 0 {
		keys = []hints.Hint{{Key: "Left and Right", Action: "Buttons"}, {Key: "OK", Action: "Open"}, {Key: "Down or Back", Action: "Return"}}
	}
	return hints.DrawOn(dst, s.Hero.Regular, theme.EventInk, keys)
}

// DrawFocus shows a move between the two buttons.
func (s *Screen) DrawFocus(dst *image.RGBA, focus int) image.Rectangle {
	var area image.Rectangle
	for i := range buttons {
		at := buttonAt(i)
		area = area.Union(image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.EventTextWidth, theme.EventActionHeight))})
	}
	s.Clear(dst, area)
	s.drawButtons(dst, focus)
	return area
}
