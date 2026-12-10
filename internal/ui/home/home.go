// Package home draws the TV shell. A rail of destinations sits on the left,
// the section of the current destination beside it, where you are along the
// top, and the keys that work along the bottom.
package home

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/list"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

// View is where the focus is. The zero View is the start: the rail, on the
// first destination.
type View struct {
	Section int
	Group   int
	InPane  bool
}

var keyHints = [...][]hints.Hint{
	railHints: {{Key: "Arrows", Action: "Move"}},
	openHints: {{Key: "Arrows", Action: "Move"}, {Key: "OK", Action: "Open"}},
	paneHints: {{Key: "Arrows", Action: "Move"}, {Key: "Back", Action: "Close"}},
}

const (
	railHints = iota
	openHints
	paneHints
)

// Screen draws the shell into a caller-owned frame.
type Screen struct {
	fonts    *text.Fonts
	sections []Section
	summary  [][]string
	damage   []image.Rectangle
}

func New(sections []Section) (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	summary := make([][]string, len(sections))
	for i, section := range sections {
		summary[i] = fonts.Wrap(theme.SummarySize, theme.SummaryWidth, section.Summary)
	}
	return &Screen{fonts: fonts, sections: sections, summary: summary}, nil
}

// Draw paints the whole frame for view.
func (s *Screen) Draw(dst *image.RGBA, view View, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	s.drawLocation(dst, view)
	topbar.DrawTime(dst, s.fonts, now)
	for i := range s.sections {
		s.drawRailRow(dst, view, i)
	}
	s.drawPane(dst, view)
	hints.Draw(dst, s.fonts, keyHints[hintSet(s.sections, view)])
	return dst.Bounds()
}

// Update repaints only what differs between two views and returns those
// regions. The returned slice is reused by the next call.
func (s *Screen) Update(dst *image.RGBA, from, to View) []image.Rectangle {
	s.damage = s.damage[:0]
	if from.InPane != to.InPane || (to.InPane && from.Section != to.Section) {
		s.damage = append(s.damage, s.drawLocation(dst, to))
	}
	for i := range s.sections {
		if railLook(from, i) != railLook(to, i) {
			s.damage = append(s.damage, s.drawRailRow(dst, to, i))
		}
	}
	if from.Section != to.Section {
		s.damage = append(s.damage, s.drawPane(dst, to))
	} else if section := s.sections[to.Section]; section.Enterable() {
		for i := range section.Groups {
			if groupLook(from, i) != groupLook(to, i) {
				s.damage = append(s.damage, s.drawGroupRow(dst, section, to, i))
			}
		}
		if from.Group != to.Group {
			s.damage = append(s.damage, s.drawFacts(dst, section.Groups[to.Group]))
		}
	}
	if set := hintSet(s.sections, to); set != hintSet(s.sections, from) {
		s.damage = append(s.damage, hints.Draw(dst, s.fonts, keyHints[set]))
	}
	return s.damage
}

// DrawTime repaints the date and time.
func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func (s *Screen) DrawNotice(dst *image.RGBA, message string) {
	area := hints.Bounds()
	paint.Fill(dst, area, theme.Background)
	clipped := dst.SubImage(area).(*image.RGBA)
	s.fonts.Draw(clipped, image.Pt(area.Min.X, area.Min.Y+theme.HintBaseline), theme.HintSize, theme.Pending, message)
}

func (s *Screen) drawLocation(dst *image.RGBA, view View) image.Rectangle {
	if view.InPane {
		return topbar.DrawLocation(dst, s.fonts, s.sections[view.Section].Label)
	}
	return topbar.DrawLocation(dst, s.fonts, "")
}

func hintSet(sections []Section, view View) int {
	switch {
	case view.InPane:
		return paneHints
	case sections[view.Section].Enterable() || sections[view.Section].Launch:
		return openHints
	}
	return railHints
}

func railLook(view View, index int) list.Look {
	switch {
	case index != view.Section:
		return list.Plain
	case view.InPane:
		return list.Selected
	}
	return list.Focused
}

func groupLook(view View, index int) list.Look {
	switch {
	case index != view.Group:
		return list.Plain
	case view.InPane:
		return list.Focused
	}
	return list.Selected
}

func (s *Screen) drawRailRow(dst *image.RGBA, view View, index int) image.Rectangle {
	top := theme.BodyTop + index*(theme.RailRowHeight+theme.RailRowGap)
	row := image.Rect(theme.Left, top, theme.Left+theme.RailWidth, top+theme.RailRowHeight)
	ink := list.Row(dst, row, railLook(view, index))
	section := s.sections[index]
	x := row.Min.X + theme.RowPadding
	s.fonts.Draw(dst, image.Pt(x, top+theme.RailLabelY), theme.RailLabelSize, ink, section.Label)
	s.fonts.Draw(dst, image.Pt(x, top+theme.RailDetailY), theme.MinText, theme.Secondary, section.Status)
	return row
}

func (s *Screen) drawPane(dst *image.RGBA, view View) image.Rectangle {
	pane := image.Rect(theme.PaneEdge, theme.BodyTop, theme.PaneRight, theme.BodyBottom)
	paint.Fill(dst, pane, theme.Background)
	section := s.sections[view.Section]
	x := theme.PaneLeft
	s.fonts.Draw(dst, image.Pt(x, theme.TitleBaseline), theme.TitleSize, theme.Text, section.Label)

	state := theme.Pending
	if section.Ready {
		state = theme.Ready
	}
	dotTop := theme.StatusY - theme.StatusSize/3 - theme.StatusDot/2
	paint.Rounded(dst, image.Rect(x, dotTop, x+theme.StatusDot, dotTop+theme.StatusDot), theme.StatusDot/2, state)
	s.fonts.Draw(dst, image.Pt(x+theme.StatusDot+theme.StatusGap, theme.StatusY), theme.StatusSize, theme.Secondary, section.Status)

	if section.Enterable() {
		for i := range section.Groups {
			s.drawGroupRow(dst, section, view, i)
		}
		s.drawFacts(dst, section.Groups[view.Group])
		return pane
	}

	y := theme.SummaryY
	for _, line := range s.summary[view.Section] {
		s.fonts.Draw(dst, image.Pt(x, y), theme.SummarySize, theme.Text, line)
		y += theme.SummaryLine
	}
	if len(section.Planned) == 0 {
		return pane
	}
	y += theme.PlannedGap - theme.SummaryLine
	s.fonts.Draw(dst, image.Pt(x, y), theme.CaptionSize, theme.Secondary, plannedCaption)
	for _, item := range section.Planned {
		y += theme.PlannedLine
		s.fonts.Draw(dst, image.Pt(x, y), theme.PlannedSize, theme.Text, item)
	}
	return pane
}

func (s *Screen) drawGroupRow(dst *image.RGBA, section Section, view View, index int) image.Rectangle {
	top := theme.GroupTop + index*(theme.GroupRowHeight+theme.GroupRowGap)
	row := image.Rect(theme.PaneEdge, top, theme.PaneEdge+theme.GroupWidth, top+theme.GroupRowHeight)
	ink := list.Row(dst, row, groupLook(view, index))
	s.fonts.Draw(dst, image.Pt(theme.PaneLeft, top+theme.GroupLabelY), theme.GroupLabelSize, ink, section.Groups[index].Label)
	return row
}

func (s *Screen) drawFacts(dst *image.RGBA, group Group) image.Rectangle {
	area := image.Rect(theme.FactsLeft, theme.GroupTop, theme.PaneRight, theme.BodyBottom)
	paint.Fill(dst, area, theme.Background)
	for i, fact := range group.Facts {
		top := theme.GroupTop + i*theme.FactPitch
		s.fonts.Draw(dst, image.Pt(theme.FactsLeft, top+theme.FactLabelY), theme.MinText, theme.Secondary, fact.Label)
		s.fonts.Draw(dst, image.Pt(theme.FactsLeft, top+theme.FactValueY), theme.FactValueSize, theme.Text, fact.Value)
	}
	return area
}
