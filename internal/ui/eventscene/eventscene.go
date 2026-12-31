// Package eventscene draws game events over a moving pixel seascape, from the
// choice of an event to the moment it is ready to collect. The design is in
// docs/design/pokemon-events.html.
package eventscene

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
	"github.com/NickBevers/iglo-home/internal/ui/viewport"
)

type Step int

const (
	Browse Step = iota
	Review
	Applying
	Ready
	Failed
)

type Event struct{ ID, Title, Detail, Group string }

type State struct {
	Step     Step
	Game     string
	Events   []Event
	Selected int
	// Title, Lines, Collect and Buttons belong to the dialog.
	Title   string
	Lines   []string
	Collect string
	Place   string // where the event save has it, when the server said so
	Buttons []string
	// Start is when an apply came on screen, Confirmed when the server said
	// that it worked.
	Start, Confirmed time.Time
}

// Focus is where the remote is on the page of events.
type Focus int

const (
	OnRow Focus = iota
	OnTabs
	OnHeader // reached from the tabs
)

// Header is the button in the header that has the keys.
type Header int

const (
	NoButton Header = iota
	AtSettings
	AtHome
)

// View is a state with what the screen around it knows.
type View struct {
	State
	Section  string
	Notice   string
	Focus    int // the button of a dialog
	Remote   Focus
	Header   Header
	Settings bool // the header has a settings button
	Now      time.Time
	Animated bool
	// Chrome draws the header buttons, which a dialog must darken too.
	Chrome func()
}

type Screen struct {
	hero        hero.Type
	fonts, bold *text.Fonts // those of hero
	stills      [looks]*image.RGBA
	still       *image.RGBA
	accent      color.RGBA
	stencil     stencil
	start       time.Time
	moving      []*light
	rows        []image.Rectangle // one per line of reflections
	turn        int
	damage      []image.Rectangle
	digits      [len(digits)]*image.Alpha
	apply       applyView
}

func New() (*Screen, error) {
	shared, err := hero.New()
	if err != nil {
		return nil, err
	}
	s := &Screen{hero: shared, fonts: shared.Regular, bold: shared.Bold}
	s.drawDigits()
	return s, nil
}

func (s *Screen) Draw(dst *image.RGBA, view View) image.Rectangle {
	event := view.Events[view.Selected]
	l := lookOf(event)
	if s.stills[l] == nil {
		s.stills[l] = paintStill(l)
	}
	s.still, s.accent = s.stills[l], palettes[l].Accent
	if s.start.IsZero() {
		s.start = view.Now
	}
	restore(dst, s.still, dst.Bounds())
	topbar.WriteLocation(dst, s.fonts, view.Section, "Events")
	topbar.WriteSectionTime(dst, s.fonts, view.Now)
	covered := append(s.drawEvent(dst, view, event), s.drawShelf(dst, view)...)
	s.DrawHints(dst, view)
	s.moving = s.moving[:0]
	lights := lightsOf(l)
	for i := range lights {
		if !overlaps(lights[i].slot, covered) {
			s.moving = append(s.moving, &lights[i])
		}
	}
	s.rows = s.rows[:0]
	band := -1
	for _, l := range slices.SortedStableFunc(slices.Values(s.moving), func(a, b *light) int { return a.band - b.band }) {
		if l.drift == 0 {
			continue
		}
		if l.band != band {
			s.rows, band = append(s.rows, image.Rectangle{}), l.band
		}
		s.rows[len(s.rows)-1] = s.rows[len(s.rows)-1].Union(l.slot)
	}
	for range theme.EventStarTurns {
		s.drawLights(dst, view)
	}
	if view.Step != Browse {
		if view.Chrome != nil {
			view.Chrome()
		}
		dim(dst)
		s.drawDialog(dst, view)
	}
	return dst.Bounds()
}

// Advance draws the next frame of what moves. The result is valid until the
// next call.
func (s *Screen) Advance(dst *image.RGBA, view View) []image.Rectangle {
	if view.Step == Applying {
		return s.advanceApply(dst, view)
	}
	return s.drawLights(dst, view)
}

func (s *Screen) drawLights(dst *image.RGBA, view View) []image.Rectangle {
	var at time.Duration
	if view.Animated {
		at = view.Now.Sub(s.start)
	}
	// The reflections and fireflies lie in three bands. The stars are far apart and take
	// turns. That keeps the regions few without copying the sky between them.
	s.damage = append(s.damage[:0], s.rows...)
	s.turn = (s.turn + 1) % theme.EventStarTurns
	still := func(i int, l *light) bool { return l.drift == 0 && i%theme.EventStarTurns != s.turn }
	// Slots can overlap, so all of them clear before the first light.
	for i, l := range s.moving {
		if still(i, l) {
			continue
		}
		restore(dst, s.still, l.slot)
		if l.drift == 0 {
			s.damage = append(s.damage, l.slot)
		}
	}
	for i, l := range s.moving {
		if !still(i, l) {
			l.draw(dst, at)
		}
	}
	return s.damage
}

// DrawHints replaces the keys along the bottom, on the page without a dialog.
func (s *Screen) DrawHints(dst *image.RGBA, view View) image.Rectangle {
	return hints.DrawOn(dst, s.fonts, theme.EventInk, keys(view))
}

// DrawTime replaces the clock on the page without a dialog.
func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := topbar.SectionTimeBounds()
	restore(dst, s.still, area)
	topbar.WriteSectionTime(dst, s.fonts, now)
	return area
}

// drawEvent returns the areas that the lights must leave alone.
func (s *Screen) drawEvent(dst *image.RGBA, view View, event Event) []image.Rectangle {
	y := theme.EventMetaY
	meta := "Event"
	if members := view.members(groupOf(event)); len(members) > 1 {
		meta = fmt.Sprintf("Event %d of %d", slices.Index(members, view.Selected)+1, len(members))
	}
	s.hero.Meta(dst, image.Pt(theme.Left, y), s.accent, meta)
	size, lead, lines := s.hero.Title(event.Title, theme.EventTitleSizes, 2)
	y += theme.EventTitleLead + size
	for i, line := range lines {
		s.bold.Draw(dst, image.Pt(theme.Left, y+i*lead), size, theme.Text, line)
	}
	y += (len(lines)-1)*lead + theme.EventDetailGap
	for i, line := range hero.Wrap(s.fonts, theme.SummarySize, theme.EventTextWidth, 2, event.Detail) {
		if i > 0 {
			y += theme.EventDetailLine
		}
		s.fonts.Draw(dst, image.Pt(theme.Left, y), theme.SummarySize, theme.EventMuted, line)
	}
	y += theme.EventNoteGap
	if view.Step == Browse && view.Notice != "" {
		s.icon(dst, save, image.Pt(theme.Left+theme.EventNoteIcon/2, y-theme.MinText/3), theme.EventNoteIcon, 0, theme.EventNote)
		s.fonts.Draw(dst, image.Pt(theme.Left+theme.EventNoteInset, y), theme.MinText, theme.EventNote,
			hero.Fit(s.fonts, theme.MinText, theme.EventTextWidth-theme.EventNoteInset, view.Notice))
	}
	y += theme.EventActionGap
	button, middle, ink := s.hero.Button(dst, image.Pt(theme.Left, y), s.accent, view.Remote == OnRow, "Review event")
	s.icon(dst, arrow, middle, theme.EventActionIcon, 0, ink)
	return []image.Rectangle{image.Rect(theme.Left, 0, theme.Left+theme.EventTextWidth, button.Max.Y), image.Rect(0, 0, theme.Width, theme.HeaderBaseline+theme.HeaderSpacing)}
}

func (s *Screen) drawShelf(dst *image.RGBA, view View) []image.Rectangle {
	group := groupOf(view.Events[view.Selected])
	members := view.members(group)
	count, selected := len(members), slices.Index(members, view.Selected)
	first := viewport.Reveal(selected-theme.EventCards/2, selected, selected+1, theme.EventCards, count)
	tabs, room := s.measureTabs(view)
	room = min(theme.EventTextWidth, room)
	heading := s.bold.Fit(theme.BrowserLabelSize, room, view.Game)
	s.bold.Draw(dst, image.Pt(theme.Left, theme.EventShelfY), theme.BrowserLabelSize, theme.Text, heading)
	covered := []image.Rectangle{image.Rect(theme.Left, theme.EventShelfY-theme.BrowserLabelSize, theme.Left+room, theme.EventCardTop)}
	if len(tabs) > 0 {
		left := theme.Left + s.bold.Width(theme.BrowserLabelSize, heading) + theme.EventCardGap
		covered = append(covered, s.drawTabs(dst, view, tabs, group, left))
	}
	if count > theme.EventCards {
		// The arrows show on which side more events wait.
		y, side := theme.EventShelfY-theme.EventChevron, theme.EventChevron
		hero.Chevrons(dst, theme.Right, theme.EventShelfY, s.accent, first > 0, first+theme.EventCards < count)
		covered = append(covered, image.Rect(theme.Right-7*side, y-2*side, theme.Right, y+2*side))
	}
	for i := first; i < min(first+theme.EventCards, count); i++ {
		left := theme.Left + (i-first)*(theme.EventCardWidth+theme.EventCardGap)
		card := image.Rect(left, theme.EventCardTop, left+theme.EventCardWidth, theme.EventCardTop+theme.EventCardHeight)
		covered = append(covered, card)
		s.drawCard(dst, card, view.Events[members[i]], i == selected, view.Remote == OnRow)
	}
	return covered
}

func (s *Screen) drawCard(dst *image.RGBA, card image.Rectangle, event Event, chosen, focused bool) {
	border, edge, fill := 1, theme.EventCardEdge, theme.EventCard
	if chosen {
		edge, fill = theme.EventMuted, theme.EventCardChosen
		if focused {
			border, edge = theme.EventCardBorder, s.accent
		}
	}
	paint.Outlined(dst, card, theme.EventCardRadius, border, edge, fill)
	colours := palettes[lookOf(event)]
	middle := (card.Min.Y + card.Max.Y) / 2
	s.stencil.draw(dst, card, iconOf(event), image.Pt(card.Min.X+theme.EventCardPad+theme.EventCardIcon/2, middle),
		theme.EventCardIcon, tilt, colours.Accent, colours.Mark, 255)
	s.hero.CardText(dst, card, event.Title, event.Detail)
}

func (s *Screen) icon(dst *image.RGBA, shape icon, middle image.Point, size, angle float64, ink color.RGBA) {
	s.stencil.draw(dst, dst.Bounds(), shape, middle, size, angle, ink, ink, 255)
}

func overlaps(area image.Rectangle, covered []image.Rectangle) bool {
	for _, c := range covered {
		if area.Overlaps(c) {
			return true
		}
	}
	return false
}

func dim(dst *image.RGBA) {
	var dark [3][256]uint8
	shade := theme.EventBackdrop
	for value := range 256 {
		pixel := [4]uint8{uint8(value), uint8(value), uint8(value)}
		mix(pixel[:], color.RGBA{R: shade.R, G: shade.G, B: shade.B}, int(shade.A))
		dark[0][value], dark[1][value], dark[2][value] = pixel[0], pixel[1], pixel[2]
	}
	for i := 0; i+3 < len(dst.Pix); i += 4 {
		pixel := dst.Pix[i : i+3 : i+3]
		pixel[0], pixel[1], pixel[2] = dark[0][pixel[0]], dark[1][pixel[1]], dark[2][pixel[2]]
	}
}
