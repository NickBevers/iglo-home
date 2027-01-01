package filmgallery

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/headersearch"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

// shown is what a list has on screen, to tell what a key changes.
type shown struct {
	large       large
	pills       pills
	count       string
	search      bool // Search has the keys
	keys        []hints.Hint
	first, top  int // of the shelf
	accent      color.RGBA
	headerAlone bool // a button of the header has the keys
}

type large struct{ meta, title, lead string }

type pills struct {
	focus, active int
	accent        color.RGBA
	lit           bool
}

// navPills is the number of names in the row. Search is in the header.
func (l Layout) navPills() int {
	if l.Pills {
		return max(0, l.SearchIndex())
	}
	return l.Navigation
}

// empty says that the page has no title to show.
func (l Layout) empty(count int) bool { return l.Landing == nil && count <= l.Navigation }

func shelfArea() image.Rectangle {
	return image.Rect(theme.Left-ringReach, theme.FilmShelvesTop, theme.Right+ringReach, theme.FilmShelfBottom)
}

func largeArea() image.Rectangle {
	return image.Rect(theme.Left-theme.GameTilePad, theme.HeaderBaseline+theme.HeaderSpacing, theme.Left+theme.EventTextWidth, theme.FilmPillTop)
}

func pillArea() image.Rectangle {
	return image.Rect(theme.Left, theme.FilmPillTop, theme.Right, theme.FilmPillTop+theme.GameGroupHeight)
}

// countRight is where the number of titles ends, left of the header buttons.
const countRight = theme.SectionSearchLeft - theme.SettingsGearGap

// headerText is the room of the path and the count.
func headerText() image.Rectangle {
	return image.Rect(theme.Left, theme.SafeY, countRight, theme.HeaderBaseline+theme.HeaderSpacing)
}

// selection is the card that the page is about, also while a pill has the keys.
func (l Layout) selection(count, focus int) (int, bool) {
	if count <= l.Navigation {
		return 0, false
	}
	if focus < l.Navigation {
		focus = max(l.Navigation, min(count-1, l.GridFocus))
	}
	return focus, true
}

// follow gives the scene the colours of the selection. While its artwork loads
// the look stays as it is.
func (s *Screen) follow(page browser.Page, layout Layout, focus int) {
	at, ok := layout.selection(len(page.Rows), focus)
	switch {
	case !ok || page.Rows[at].ArtKey == "":
		s.own = plainLook()
	default:
		if known, ready := s.lookOf(page, page.Rows[at].ArtKey); ready {
			s.own = plainLook()
			if known.tinted {
				s.own.Palette = known.palette
			}
		}
	}
	s.scene.Follow(s.own, s.Clock(), s.Animated())
}

func (s *Screen) plan(page browser.Page, layout Layout, focus int) shown {
	count := len(page.Rows)
	next := shown{accent: s.accent(), headerAlone: page.HeaderFocused, large: largeText(page, layout, focus)}
	next.search = layout.HasHeaderSearch() && focus == layout.SearchIndex() && !page.HeaderFocused
	next.pills = pills{focus: -1, active: layout.Active, accent: s.accent()}
	if focus < layout.navPills() {
		next.pills.focus, next.pills.lit = focus, !page.HeaderFocused
	}
	first, end := 0, 0
	if layout.Landing != nil {
		next.top = layout.topShelf(count, focus)
	} else if !layout.empty(count) {
		first, end = layout.Visible(count, focus)
		next.first = first
		end = min(count, first+layout.completeRows()*layout.Columns())
	}
	switch {
	case layout.Total > 0 && first < end:
		next.count = fmt.Sprintf("%d to %d of %d titles", layout.Offset+first-layout.Navigation+1,
			min(layout.Total, layout.Offset+end-layout.Navigation), layout.Total)
	}
	next.keys = keys(page, layout, focus, s.Settings)
	return next
}

// largeText belongs to the focus.
func largeText(page browser.Page, layout Layout, focus int) (text large) {
	count := len(page.Rows)
	if layout.empty(count) {
		text = large{meta: page.Title, title: page.Title, lead: page.Notice}
		if state := layout.Empty; state != nil {
			text = large{meta: state.Heading, title: state.Title, lead: state.Body}
		} else if text.lead == "" {
			text.title = "No titles yet"
		}
		return text
	}
	at, ok := layout.selection(count, focus)
	switch {
	case focus < layout.navPills():
		text = large{meta: page.Section, title: page.Rows[focus].Title}
		if focus == layout.Active && layout.Total > 0 {
			text.lead = fmt.Sprintf("%d titles", layout.Total)
		}
	case ok:
		row := page.Rows[at]
		text = large{meta: row.Meta, title: row.Title, lead: row.Lead}
		if text.meta == "" {
			text.meta = page.Title
		}
	default:
		text = large{meta: page.Section, title: page.Title}
	}
	if page.Notice != "" {
		text.lead = page.Notice
	}
	return text
}

func keys(page browser.Page, layout Layout, focus int, settings bool) []hints.Hint {
	count := len(page.Rows)
	back := hints.Hint{Key: "Back", Action: page.Section}
	if page.Title == page.Section {
		back.Action = "Home"
	}
	ok := hints.Hint{Key: "OK", Action: "Open"}
	cards := count > layout.Navigation
	switch {
	case page.HeaderFocused:
		return []hints.Hint{{Key: "Left and Right", Action: "Buttons"}, ok, {Key: "Down or Back", Action: "Return"}}
	case layout.HasHeaderSearch() && focus == layout.SearchIndex():
		next := "Home"
		if settings {
			next = "Settings"
		}
		return []hints.Hint{{Key: "OK", Action: "Search"}, {Key: "Right", Action: next}, {Key: "Down", Action: "Categories"}, back}
	case focus < layout.Navigation:
		var all []hints.Hint
		if layout.navPills() > 1 {
			all = append(all, hints.Hint{Key: "Left and Right", Action: "Categories"})
		}
		if cards {
			all = append(all, hints.Hint{Key: "Down", Action: "Titles"})
		}
		all = append(all, ok)
		if layout.HasHeaderSearch() {
			all = append(all, hints.Hint{Key: "Up", Action: "Search"})
		}
		return append(all, back)
	case !cards:
		return []hints.Hint{back}
	}
	all := []hints.Hint{{Key: "Arrows", Action: "Choose"}, ok}
	if layout.Pills {
		return append(all, hints.Hint{Key: "Back", Action: "Categories"})
	}
	if layout.Navigation > 0 && layout.Move(count, focus, input.Up) < layout.Navigation {
		all = append(all, hints.Hint{Key: "Up", Action: "Categories"})
	}
	return append(all, back)
}

func (s *Screen) drawList(dst *image.RGBA, page browser.Page, layout Layout, focus int) {
	s.follow(page, layout, focus)
	// Nothing moves behind the header, the large text and the shelf.
	s.scene.Stage.Layout(theme.FilmPillTop, []image.Rectangle{
		image.Rect(0, 0, theme.Width, theme.HeaderBaseline+theme.HeaderSpacing),
		image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, theme.FilmPillTop),
	})
	s.scene.Stage.Paint(dst, dst.Rect)
	s.shown = s.plan(page, layout, focus)
	s.drawPath(dst, page)
	topbar.WriteClock(dst, s.fonts, s.Clock())
	s.drawCount(dst)
	if layout.HasHeaderSearch() {
		headersearch.Draw(dst, s.shown.search)
	}
	s.drawLarge(dst, layout.empty(len(page.Rows)))
	s.drawPills(dst, page, layout)
	s.drawShelf(dst, page, layout, focus)
	hints.DrawOn(dst, s.fonts, theme.EventInk, s.shown.keys)
}

func (s *Screen) drawListFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	s.follow(page, layout, focus)
	before := s.shown
	s.shown = s.plan(page, layout, focus)
	now, empty := s.shown, layout.empty(len(page.Rows))
	var damage []image.Rectangle
	renew := func(area image.Rectangle, paint func()) {
		s.scene.Stage.Paint(dst, area)
		paint()
		damage = append(damage, area)
	}
	if now.large != before.large || now.accent != before.accent {
		renew(largeArea(), func() { s.drawLarge(dst, empty) })
	}
	if now.pills != before.pills {
		renew(pillArea(), func() { s.drawPills(dst, page, layout) })
	}
	if now.first != before.first || now.top != before.top {
		renew(shelfArea(), func() { s.drawShelf(dst, page, layout, focus) })
	} else if !empty {
		cards := []int{focus}
		if previous != focus {
			cards = []int{previous, focus}
		}
		for _, i := range cards {
			if i < layout.Navigation || i >= len(page.Rows) {
				continue
			}
			if first, end := layout.Visible(len(page.Rows), focus); i < first || i >= end {
				continue
			}
			area := s.cardBox(page, layout, i, now.first).Inset(-ringReach).Intersect(shelfArea())
			if !area.Empty() {
				renew(area, func() { s.drawCard(dst, page, layout, i, now.first, i == focus) })
			}
		}
	}
	if now.search != before.search && layout.HasHeaderSearch() {
		damage = append(damage, headersearch.Draw(dst, now.search))
	}
	if now.count != before.count {
		// The name of the page ends before the count.
		renew(headerText(), func() {
			s.drawPath(dst, page)
			s.drawCount(dst)
		})
	}
	if !slices.Equal(now.keys, before.keys) {
		damage = append(damage, hints.DrawOn(dst, s.fonts, theme.EventInk, now.keys))
	}
	return damage
}

func (s *Screen) drawListArtwork(dst *image.RGBA, page browser.Page, layout Layout, focus int, key string) []image.Rectangle {
	var damage []image.Rectangle
	if at, ok := layout.selection(len(page.Rows), focus); ok && page.Rows[at].ArtKey == key {
		damage = s.drawListFocus(dst, page, layout, focus, focus)
	}
	if layout.empty(len(page.Rows)) {
		return damage
	}
	first, end := layout.Visible(len(page.Rows), focus)
	for i := first; i < end; i++ {
		if page.Rows[i].ArtKey != key {
			continue
		}
		area := s.cardBox(page, layout, i, s.shown.first).Inset(-ringReach).Intersect(shelfArea())
		if !area.Empty() {
			s.scene.Stage.Paint(dst, area)
			s.drawCard(dst, page, layout, i, s.shown.first, i == focus)
			damage = append(damage, area)
		}
	}
	return damage
}

// DrawTime replaces the clock.
func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := topbar.ClockBounds()
	s.scene.Stage.Paint(dst, area)
	topbar.WriteClock(dst, s.fonts, now)
	return area
}

// Waiting says that the scene does not show the selection yet.
func (s *Screen) Waiting() bool { return s.scene.Waiting() }

// Advance draws the next frame of the scene. When page is true the page has to
// be drawn again in full.
func (s *Screen) Advance(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	return s.scene.Advance(dst, now)
}

func (s *Screen) drawPath(dst *image.RGBA, page browser.Page) {
	if page.Title == page.Section || page.Title == "" {
		topbar.WriteLocation(dst, s.fonts, page.Section)
		return
	}
	room := countRight - s.fonts.Width(theme.MinText, s.shown.count) - theme.SettingsGearGap - theme.Left - topbar.LocationWidth(s.fonts, page.Section)
	topbar.WriteLocation(dst, s.fonts, page.Section, hero.Fit(s.fonts, theme.HeaderSize, room, page.Title))
}

func (s *Screen) drawCount(dst *image.RGBA) {
	label := s.shown.count
	if label == "" {
		return
	}
	s.fonts.Draw(dst, image.Pt(countRight-s.fonts.Width(theme.MinText, label), s.fonts.CenteredBaseline(theme.MinText, theme.SectionHeaderCenterY, label)),
		theme.MinText, theme.EventMuted, label)
}

func (s *Screen) drawLarge(dst *image.RGBA, empty bool) {
	text := s.shown.large
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), s.shown.accent, s.hero.FitMeta(text.meta, theme.EventTextWidth))
	sizes, gap, limit := theme.FilmListTitles, theme.FilmListLeadGap, 1
	if empty {
		// An explanation can be longer than one line.
		sizes, gap, limit = theme.FilmEmptyTitles, gap-6, 2
	}
	size, lead, lines := s.hero.Title(text.title, sizes, 2)
	y := theme.EventMetaY + theme.EventTitleLead + size + (len(lines)-1)*lead
	for i, line := range lines {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, y-(len(lines)-1-i)*lead), size, theme.Text, line)
	}
	for i, line := range hero.Wrap(s.fonts, theme.SummarySize, theme.EventTextWidth, limit, text.lead) {
		s.fonts.Draw(dst, image.Pt(theme.Left, y+gap+i*theme.FilmEmptyLine), theme.SummarySize, theme.EventMuted, line)
	}
}

// pillWindow is the run of names that fits in the row.
func (s *Screen) pillWindow(count int, width func(int) int) (first, end int) {
	at := s.shown.pills.focus
	if at < 0 {
		at = max(0, min(count-1, s.shown.pills.active))
	}
	const all = theme.Right - theme.Left
	first, end = hero.Window(count, at, width, all, theme.GameGroupGap)
	if end-first < count {
		first, end = hero.Window(count, at, width, all-theme.GameArrowsWidth-theme.GameGroupGap, theme.GameGroupGap)
	}
	return first, end
}

// pillName is a name of the row as it is drawn.
func (s *Screen) pillName(title string) string {
	return hero.Fit(s.bold, theme.GameGroupText, theme.EventTextWidth/2-2*theme.GameGroupPad, title)
}

// Whole is what the last draw shows completely: the names above the shelf, and
// the cards below them.
func (s *Screen) Whole(rows []browser.Row, layout Layout, focus int) (pill, pillEnd, first, end int) {
	pillEnd = layout.Navigation
	if count := layout.navPills(); layout.Pills && count > 0 {
		pill, pillEnd = s.pillWindow(count, func(i int) int { return s.hero.PillWidth(s.pillName(rows[i].Title)) })
	}
	if layout.Landing != nil {
		first, end = len(rows), len(rows)
		for i := layout.Navigation; i < len(rows); i++ {
			if box := layout.landingBox(len(rows), i, s.shown.top); !box.Empty() && box.In(shelfArea()) {
				first, end = min(first, i), i+1
			}
		}
		return pill, pillEnd, first, end
	}
	first, end = layout.Visible(len(rows), focus)
	return pill, pillEnd, first, min(end, first+layout.completeRows()*layout.Columns())
}

func (s *Screen) drawPills(dst *image.RGBA, page browser.Page, layout Layout) {
	shown := s.shown.pills
	count := layout.navPills()
	if count == 0 {
		return
	}
	name := func(i int) string {
		return s.pillName(page.Rows[i].Title)
	}
	width := func(i int) int { return s.hero.PillWidth(name(i)) }
	first, end := s.pillWindow(count, width)
	if end-first < count {
		hero.Chevrons(dst, theme.Right-theme.GameArrowsInset, theme.FilmPillTop+theme.GameGroupHeight/2+theme.EventChevron,
			shown.accent, first > 0, end < count)
	}
	x := theme.Left
	for i := first; i < end; i++ {
		box := image.Rect(x, theme.FilmPillTop, x+width(i), theme.FilmPillTop+theme.GameGroupHeight)
		s.hero.Pill(dst, box, shown.accent, i == shown.active, i == shown.focus && shown.lit, name(i))
		x = box.Max.X + theme.GameGroupGap
	}
}

func (s *Screen) drawShelf(dst *image.RGBA, page browser.Page, layout Layout, focus int) {
	if layout.Landing != nil {
		s.drawLanding(dst, page, layout, focus)
		return
	}
	if layout.empty(len(page.Rows)) {
		return
	}
	first, end := layout.Visible(len(page.Rows), focus)
	for i := first; i < end; i++ {
		s.drawCard(dst, page, layout, i, first, i == focus)
	}
}
