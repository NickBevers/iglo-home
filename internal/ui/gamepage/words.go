package gamepage

import (
	"image"
	"strconv"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// wordsPlan gives the lines of a page of text and where its parts begin.
type wordsPlan struct {
	size, lead         int
	title, text, small []string
	y                  int // baseline of the last line of the title
	steps, button      int
}

func (s *Screen) planWords(words *Words) (p wordsPlan) {
	sizes := theme.GameWordsTitles
	if words.PIN != "" {
		sizes = theme.GamePINTitles
	}
	p.size, p.lead, p.title = s.hero.Title(words.Heading, sizes, 2)
	p.y = theme.EventMetaY + theme.EventTitleLead + p.size + (len(p.title)-1)*p.lead
	if words.Text != "" {
		p.text = hero.Wrap(s.hero.Regular, theme.GameWordsSize, theme.EventTextWidth, 2, words.Text)
	}
	if words.More != "" {
		p.small = hero.Wrap(s.hero.Regular, theme.MinText, theme.EventTextWidth, 2, words.More)
	}
	end := p.y + theme.GameWordsText + max(0, len(p.text)-1)*theme.GameWordsLead
	switch p.steps = end + theme.GameWordsSteps; {
	case len(words.Steps) > 0:
		p.button = p.steps + (len(words.Steps)-1)*theme.GameWordsStep + theme.GameWordsLast
	case len(p.small) > 0:
		p.button = end + len(p.small)*theme.GameWordsMoreLead + theme.GameWordsNote
	default:
		p.button = end + theme.GameWordsAlone
	}
	return p
}

func (s *Screen) drawWords(dst *image.RGBA, view *View) {
	words := *view.Words
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), view.accent(), words.Meta)
	if words.Waits {
		for i := range theme.GameTilesShown {
			at := image.Pt(theme.Left+i*theme.GameTilePitch, theme.GameTileTop)
			paint.Rounded(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.GameTileSize, theme.GameTileSize))}, theme.GameTileRadius, theme.EventCard)
		}
		if view.Waited < 2 {
			words.Text = ""
		}
		if view.Waited < 1 {
			return
		}
	}
	p := s.planWords(&words)
	for i, line := range p.title {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, p.y+(i+1-len(p.title))*p.lead), p.size, theme.Text, line)
	}
	if words.PIN != "" {
		s.drawPIN(dst, view)
		return
	}
	y := p.y + theme.GameWordsText
	for i, line := range p.text {
		s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GameWordsLead), theme.GameWordsSize, theme.EventMuted, line)
	}
	y += max(0, len(p.text)-1)*theme.GameWordsLead + theme.GameWordsMore
	for i, line := range p.small {
		s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GameWordsMoreLead), theme.MinText, theme.Secondary, line)
	}
	for i, step := range words.Steps {
		s.drawStep(dst, view, p.steps+i*theme.GameWordsStep, i+1, step)
	}
	s.drawWordsButton(dst, view)
}

// drawPIN draws the digits, how long they work and what to do with them.
func (s *Screen) drawPIN(dst *image.RGBA, view *View) {
	words := view.Words
	edge, fill := blend(theme.EventCard, view.accent(), theme.GameDiscEdge), blend(theme.EventCard, view.accent(), theme.GameDiscTint)
	for i, digit := range words.PIN {
		at := image.Pt(theme.Left+i*theme.GamePINPitch, theme.GamePINTop)
		box := image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.GamePINWidth, theme.GamePINHeight))}
		paint.Outlined(dst, box, theme.GamePINRadius, 2, edge, fill)
		left := (theme.GamePINWidth - s.hero.Bold.Width(theme.GamePINSize, string(digit))) / 2
		s.hero.Bold.Draw(dst, at.Add(image.Pt(left, theme.GamePINBase)), theme.GamePINSize, theme.Text, string(digit))
	}
	s.hero.Bold.Draw(dst, image.Pt(theme.Left, theme.GamePINUntil), theme.GameWordsSize, view.accent(), words.Text)
	for i, step := range words.Steps {
		s.drawStep(dst, view, theme.GamePINSteps+i*theme.GameWordsStep, i+1, step)
	}
}

func (s *Screen) drawStep(dst *image.RGBA, view *View, y, number int, step string) {
	if view.Words.Dots {
		at := image.Pt(theme.Left+theme.GameWordsDotLeft, y-theme.GameWordsDotTop)
		paint.Rounded(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.GameWordsDot, theme.GameWordsDot))}, theme.GameWordsDot/2, view.accent())
	} else {
		at := image.Pt(theme.Left, y-theme.GameWordsDiscTop)
		disc := image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.GameWordsDisc, theme.GameWordsDisc))}
		paint.Outlined(dst, disc, theme.GameWordsDisc/2, 2, blend(theme.EventCard, view.accent(), theme.GameDiscEdge), blend(theme.EventCard, view.accent(), theme.GameDiscTint))
		digit := strconv.Itoa(number)
		s.hero.Bold.Draw(dst, image.Pt(at.X+(theme.GameWordsDisc-s.hero.Bold.Width(theme.MinText, digit))/2, y), theme.MinText, view.accent(), digit)
	}
	s.hero.Regular.Draw(dst, image.Pt(theme.Left+theme.GameWordsStepLeft, y), theme.GameWordsStepSize, theme.Text,
		hero.Fit(s.hero.Regular, theme.GameWordsStepSize, theme.EventTextWidth-theme.GameWordsStepLeft, step))
}

func (s *Screen) drawWordsButton(dst *image.RGBA, view *View) image.Rectangle {
	if len(view.Items) == 0 {
		return image.Rectangle{}
	}
	top, chosen := s.planWords(view.Words).button, view.selected()
	first := *view
	if chosen != 0 {
		first.Header = AtHome // only the other button has the focus
	}
	area := s.drawAction(dst, &first, top, view.Items[0].Name, view.Items[0].Icon)
	if len(view.Items) > 1 {
		at := image.Pt(area.Max.X+theme.GameWordsNext, top+(area.Dy()-theme.GameQuietHeight)/2)
		quiet, icon, ink := s.hero.Quiet(dst, at, view.accent(), chosen == 1 && view.focused(), view.Items[1].Name, "")
		s.stencil.Draw(dst, quiet, view.Items[1].Icon, icon, theme.GameQuietIcon, 0, ink, ink)
		area = area.Union(quiet)
	}
	return area
}
