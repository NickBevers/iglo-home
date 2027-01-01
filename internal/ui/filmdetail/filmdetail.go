// Package filmdetail draws the page of one film or episode.
package filmdetail

import (
	"image"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
)

type State struct {
	Title, Overview, Notice string
	Section                 string // of the catalog
	Breadcrumb              string // the series, or the page a film was opened from
	ReturnHint              string // where Back goes
	Metadata                []string
	Left                    string // time that is still to watch
	Episode                 bool
	Progress                float64
	Actions                 []Action
	Header                  filmpage.HeaderButton // has the keys instead of the page
	Settings                bool                  // the header has a Settings button
}

type ActionKind uint8

const (
	Play ActionKind = iota
	Restart
	NextEpisode
)

type Action struct {
	Label string
	Kind  ActionKind
}

type Screen struct {
	page *filmpage.Canvas
}

func New(page *filmpage.Canvas) *Screen { return &Screen{page: page} }

func ArtworkSize(episode bool) image.Point {
	if episode {
		return image.Pt(theme.FilmStillWidth, theme.FilmStillHeight)
	}
	return image.Pt(theme.FilmPrimaryWidth, theme.FilmPrimaryHeight)
}

// Move goes along the row of buttons.
func Move(focus int, actions []Action, kind input.Kind) int {
	switch kind {
	case input.Left:
		return max(0, focus-1)
	case input.Right:
		return max(0, min(len(actions)-1, focus+1))
	}
	return focus
}

// layout places what is on the page from the height of its texts.
type layout struct {
	size, lead      int
	title, overview []string
	titleY, textY   int // first baselines
	buttons         int // top
	notice          int // baseline
}

func (s *Screen) layout(state State) (l layout) {
	kit := s.page.Type
	l.size, l.lead, l.title = kit.Title(state.Title, theme.EventTitleSizes, 2)
	l.titleY = theme.EventMetaY + theme.EventTitleLead + l.size
	under := l.titleY + (len(l.title)-1)*l.lead
	// What follows the overview keeps its room, also a notice that comes late.
	foot := theme.EventActionHeight + theme.FilmNoticeGap
	if state.Progress > 0 || state.Left != "" {
		foot += theme.FilmProgressGap + theme.FilmProgressTop
	}
	l.textY = under + theme.EventDetailGap
	room := (theme.FilmPageBottom - foot - theme.EventActionGap - l.textY) / theme.EventDetailLine
	if state.Overview != "" && room >= 0 {
		l.overview = hero.Wrap(kit.Regular, theme.SummarySize, theme.EventTextWidth, room+1, state.Overview)
	}
	if n := len(l.overview); n > 0 {
		under = l.textY + (n-1)*theme.EventDetailLine
	}
	l.buttons = under + theme.EventActionGap
	l.notice = l.buttons + foot
	return l
}

func (s *Screen) buttons(state State, top int) []image.Rectangle {
	areas := make([]image.Rectangle, len(state.Actions))
	x := theme.Left
	for i, action := range state.Actions {
		areas[i] = s.page.ButtonArea(image.Pt(x, top), action.Label)
		x = areas[i].Max.X + theme.FilmButtonGap
	}
	return areas
}

// Draw replaces the whole screen.
func (s *Screen) Draw(dst *image.RGBA, state State, focus int, poster image.Image, backdrop *image.RGBA, now time.Time, animated bool) image.Rectangle {
	l := s.layout(state)
	row := image.Rect(theme.Left, l.buttons, theme.Left, l.buttons+theme.EventActionHeight)
	for _, area := range s.buttons(state, l.buttons) {
		row = row.Union(area)
	}
	s.page.Show(backdrop, poster, theme.HintTop, []image.Rectangle{
		image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, theme.Height), row, filmpage.HeaderArea(),
	}, now, animated)
	s.page.Paint(dst, dst.Rect)

	kit := s.page.Type
	pages := []string{state.Section}
	if state.Breadcrumb != "" {
		pages = append(pages, state.Breadcrumb)
	}
	meta := state.Metadata
	if state.Episode && state.Breadcrumb != "" {
		meta = append([]string{state.Breadcrumb}, meta...)
	} else if !state.Episode {
		pages = append(pages, state.Title)
	}
	s.page.Header(dst, pages, now)
	s.page.Meta(dst, theme.EventMetaY, meta)
	for i, title := range l.title {
		kit.Bold.Draw(dst, image.Pt(theme.Left, l.titleY+i*l.lead), l.size, theme.Text, title)
	}
	for i, summary := range l.overview {
		kit.Regular.Draw(dst, image.Pt(theme.Left, l.textY+i*theme.EventDetailLine), theme.SummarySize, theme.EventNote, summary)
	}
	for i, area := range s.buttons(state, l.buttons) {
		s.page.Button(dst, area.Min, i == focus && state.Header == filmpage.NoButton, state.Actions[i].Label)
	}
	if state.Progress > 0 || state.Left != "" {
		s.drawProgress(dst, state, l.buttons+theme.EventActionHeight+theme.FilmProgressGap)
	}
	if state.Notice != "" {
		kit.Regular.Draw(dst, image.Pt(theme.Left, l.notice), theme.MinText, theme.EventNote,
			hero.Fit(kit.Regular, theme.MinText, theme.Right-theme.Left, state.Notice))
	}
	s.drawKeys(dst, state, focus)
	return dst.Rect
}

func (s *Screen) drawProgress(dst *image.RGBA, state State, top int) {
	bar := image.Rect(theme.Left, top, theme.Left+theme.FilmProgressBar, top+theme.FilmProgressTop)
	textAt := bar.Max.X + theme.FilmLeftGap
	if state.Progress > 0 {
		hero.Progress(dst, bar, state.Progress)
	} else {
		textAt = theme.Left // a length that is not known has no bar
	}
	if state.Left != "" {
		fonts := s.page.Type.Regular
		at := image.Pt(textAt, fonts.CenteredBaseline(theme.MinText, (bar.Min.Y+bar.Max.Y)/2, "0"))
		fonts.Draw(dst, at, theme.MinText, theme.EventMuted, state.Left)
	}
}

func (s *Screen) drawKeys(dst *image.RGBA, state State, focus int) image.Rectangle {
	if state.Header != filmpage.NoButton {
		return hints.DrawOn(dst, s.page.Type.Regular, theme.EventInk, filmpage.HeaderKeys(state.Header, state.Settings))
	}
	var keys []hints.Hint
	if len(state.Actions) > 1 {
		keys = append(keys, hints.Hint{Key: "Arrows", Action: "Choose"})
	}
	if focus >= 0 && focus < len(state.Actions) {
		keys = append(keys, hints.Hint{Key: "OK", Action: state.Actions[focus].Label})
	}
	if back := strings.TrimSpace(state.ReturnHint); back != "" {
		fonts := s.page.Type.Regular
		keys = append(keys, hints.Hint{Key: "Back", Action: hero.Fit(fonts, theme.HintSize, theme.EventTextWidth, back)})
	}
	return hints.DrawOn(dst, s.page.Type.Regular, theme.EventInk, keys)
}

// DrawFocus moves from one button to another. The regions are the two buttons
// and the keys.
func (s *Screen) DrawFocus(dst *image.RGBA, state State, before, focus int) []image.Rectangle {
	areas := s.buttons(state, s.layout(state).buttons)
	var damage []image.Rectangle
	for _, i := range []int{before, focus} {
		s.page.Paint(dst, areas[i])
		s.page.Button(dst, areas[i].Min, i == focus && state.Header == filmpage.NoButton, state.Actions[i].Label)
		damage = append(damage, areas[i])
	}
	return append(damage, s.drawKeys(dst, state, focus))
}
