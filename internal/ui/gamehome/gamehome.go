package gamehome

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/headersearch"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

// Header is the button in the header that has the keys. Search is part of Place.
type Header int

const (
	NoButton Header = iota
	AtSettings
	AtHome
)

// View is a state with what the screen around it knows.
type View struct {
	*State
	Place    Place
	Typing   *Typing // the keyboard of a search, instead of the selection
	Section  string
	Notice   string // takes the place of the note
	Header   Header
	Settings bool // the header has a settings button
	Tiles    map[string]*Tile
	Now      time.Time
	Animated bool
	Letter   string // shown large while the list goes by letter
}

func (v *View) selected() *Item { return v.Selected(v.Place) }
func (v *View) onRow() bool     { return v.Header == NoButton && !v.Place.Search && v.Typing == nil }

func (v *View) row() Row {
	if v.Typing != nil {
		return Matches
	}
	return v.Row(v.Place)
}

// kind tells one page from another. Each one opens with its own scene.
type kind struct {
	name         string
	grid, search bool
}

func (v *View) kind() kind {
	row := v.row()
	return kind{v.Name, row == Games, row == Matches}
}

func (v *View) look() gamescene.Look {
	if v.Typing != nil {
		return gamescene.LookOf(gamescene.Igloo, gamescene.Page)
	}
	if v.over() {
		return v.Look
	}
	return v.lookOf(v.selected())
}

// lookOf gives an item the colours of its box art.
func (v *View) lookOf(item *Item) gamescene.Look {
	look := item.Look
	if tile := v.Tiles[item.Art]; tile != nil && tile.tinted {
		look.Palette = tile.palette
	}
	return look
}

func (v *View) accent() color.RGBA {
	return color.RGBA(v.look().Palette[theme.GameAccent])
}

// FirstLook is the scene that a page opens with, before any box art.
func FirstLook(s *State) gamescene.Look {
	if s.Groups != nil {
		return s.Look
	}
	p := s.Follow(Place{})
	if len(s.Rows[s.Row(p)]) == 0 {
		return gamescene.LookOf(gamescene.Igloo, gamescene.Page)
	}
	return s.Selected(p).Look
}

type Screen struct {
	hero    hero.Type
	stage   *gamescene.Stage
	stencil gamescene.Stencil
	covered []image.Rectangle
	damage  []image.Rectangle
	page    kind
	lent    bool // another page can have changed the scene
	dated   bool // the header has the date and no Search

	started, animated bool
	// Without animation the stage would paint a new scene in the key handler. So
	// the wanted one waits here until it is painted beside the page.
	want, shown gamescene.Look
	since       time.Time
	// The scenes beside the selection, which an arrow can ask for next.
	ahead [2*theme.GameAhead + 1]gamescene.Look
	early int // so many of them are painted or not needed

	letter   shownLetter
	names    *State // that nameSize belongs to
	nameSize int    // one size for all consoles
}

// New takes the stills from outside, so that the first one can be painted while
// the page loads.
func New(stills *gamescene.Stills) (*Screen, error) {
	shared, err := hero.New()
	if err != nil {
		return nil, err
	}
	return &Screen{hero: shared, stage: gamescene.NewStage(stills)}, nil
}

// Draw replaces the whole page.
func (s *Screen) Draw(dst *image.RGBA, view View) image.Rectangle {
	s.layout(&view)
	s.follow(&view)
	s.stage.Paint(dst, dst.Rect)
	s.drawPath(dst, &view)
	s.drawClock(dst, view.Now)
	s.drawSearch(dst, &view)
	s.drawHero(dst, &view)
	s.drawHeading(dst, &view)
	s.drawBar(dst, &view)
	if view.over() {
		s.drawSurprise(dst, &view)
		s.drawNames(dst, &view)
		s.drawBelow(dst, &view, view.shelfBelow())
	} else {
		first, end := view.window()
		for i := first; i < end; i++ {
			s.drawItem(dst, &view, i)
		}
	}
	s.drawStatus(dst, &view)
	s.drawLetter(dst, &view)
	hints.DrawOn(dst, s.hero.Regular, theme.EventInk, keys(&view))
	return dst.Rect
}

func (s *Screen) drawPath(dst *image.RGBA, view *View) {
	switch {
	case s.dated:
		topbar.WriteLocation(dst, s.hero.Regular, view.Section, "Search")
	case view.Name != "":
		topbar.WriteLocation(dst, s.hero.Regular, view.Section, s.hero.Regular.Fit(theme.HeaderSize, theme.EventTextWidth, view.Name))
	default:
		topbar.WriteLocation(dst, s.hero.Regular, view.Section)
	}
}

func (s *Screen) drawClock(dst *image.RGBA, now time.Time) {
	if s.dated {
		topbar.WriteSectionTime(dst, s.hero.Regular, now)
	} else {
		topbar.WriteClock(dst, s.hero.Regular, now)
	}
}

func (s *Screen) clockArea() image.Rectangle {
	if s.dated {
		return topbar.SectionTimeBounds()
	}
	return topbar.ClockBounds()
}

// layout tells the stage where text and cards are.
func (s *Screen) layout(view *View) {
	s.dated = view.row() == Matches
	shelf := theme.Height
	s.covered = append(s.covered[:0], headerArea().Union(s.clockArea().Intersect(image.Rect(0, headerArea().Min.Y, theme.Width, headerArea().Max.Y))))
	if view.shelf() {
		shelf = view.strip().Min.Y
		if view.over() {
			shelf = theme.GameGridTop - ringReach // the scene stays when Down leads to the games
		}
		if bar := s.bar(view); !bar.Empty() {
			s.covered = append(s.covered, bar)
		}
	}
	s.covered = append(s.covered, image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, shelf))
	s.stage.Layout(shelf, s.covered)
	if s.names != view.State {
		s.names, s.nameSize = view.State, s.sizeOf(view.Names)
	}
}

// usualName is the longest name of the consoles that this TV knows.
const usualName = "Game Boy Advance"

// sizeOf is the largest size that shows every name on one line. A name that is
// longer than usual does not make the others small.
func (s *Screen) sizeOf(names []string) (size int) {
	for _, option := range theme.EventTitleSizes {
		size = option.Size
		wide := func(name string) bool { return s.hero.Bold.Reach(size, name) > theme.EventTextWidth }
		if !wide(usualName) || !slices.ContainsFunc(names, wide) {
			break
		}
	}
	return size
}

func headerArea() image.Rectangle {
	top := theme.SectionHeaderCenterY - theme.SettingsGearSize/2
	return image.Rect(theme.SectionSearchLeft, top, theme.SectionHeaderRight, top+theme.SettingsGearSize)
}

// follow names the scene of the selection.
func (s *Screen) follow(view *View) {
	look := view.look()
	if page := view.kind(); page != s.page || s.lent {
		// The page before leaves nothing to compare, so its scene goes at once. A
		// scene that nobody painted yet follows later.
		if s.started && s.stage.Stills.Ready(look) != nil {
			s.stage.Cut(look, view.Now)
			s.want, s.shown = look, look
		} else if s.lent {
			s.shown = s.stage.Look()
		}
		s.page, s.lent = page, false
	}
	// The first scene comes from the loader, and a switched setting only from
	// the settings, so painting at once holds up no key.
	if view.Animated || s.animated || !s.started {
		s.stage.Select(look, view.Now, view.Animated)
		s.want, s.shown = look, look
	}
	s.started, s.animated = true, view.Animated
	if look != s.want {
		s.want, s.since = look, view.Now
		s.stage.Stills.Request(look)
	}
	s.lookAhead(view)
}

// lookAhead names the scenes to paint while the selection rests, the closest first.
func (s *Screen) lookAhead(view *View) {
	items, at := view.Rows[view.row()], view.Place.at[view.row()]
	last := len(s.ahead) - 1
	s.ahead[last] = s.want
	if view.row() == Games && at < len(items) {
		s.ahead[last].Frame = gamescene.Page // OK opens the game in it
	}
	for i := range last {
		s.ahead[i] = s.want
		away := i/2 + 1
		if i%2 == 1 {
			away = -away
		}
		if i > 1 && view.row() == Games {
			away = away / 2 * theme.GameTilesShown // the lines above and below
		}
		if i == 0 && view.over() {
			away = 0 // where Down leads
		}
		if next := at + away; next >= 0 && next < len(items) {
			s.ahead[i] = view.lookOf(&items[next])
		}
	}
	s.early = 0
}

// paintAhead asks for one scene at a time, after the one of the selection.
func (s *Screen) paintAhead() {
	if s.early == len(s.ahead) || s.stage.Stills.Ready(s.want) == nil {
		return
	}
	if look := s.ahead[s.early]; s.stage.Stills.Ready(look) == nil {
		s.stage.Stills.Request(look)
	} else {
		s.early++
	}
}

// Waiting says that the scene does not show the selection yet.
func (s *Screen) Waiting() bool { return s.want != s.shown || s.animated && s.stage.Waiting() }

// Idle says that Advance has nothing to do until the selection moves. With
// animation there is always something.
func (s *Screen) Idle() bool { return !s.animated && !s.Waiting() && s.early == len(s.ahead) }

// Advance draws the next frame of what moves. The regions are valid until the
// next call. When page is true a new scene begins and the page has to be drawn
// again in full.
func (s *Screen) Advance(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	if s.animated {
		regions, page = s.stage.Tick(dst, now)
		if len(regions) > 0 && !page {
			s.writeLetter(dst) // the scene moves behind it
		}
	}
	s.paintAhead()
	if s.animated || !s.Waiting() {
		return regions, page
	}
	rested := now.Sub(s.since)
	if rested < 0 {
		s.since = now
	}
	if rested < theme.GameRest {
		return nil, false
	}
	if s.stage.Stills.Ready(s.want) == nil {
		s.stage.Stills.Request(s.want)
		return nil, false
	}
	s.stage.Select(s.want, now, false)
	s.shown = s.want
	return nil, true
}

// DrawChange shows a move of the remote, or new box art for the selected game.
// Only another row needs the whole page.
func (s *Screen) DrawChange(dst *image.RGBA, before, after View) []image.Rectangle {
	regions := s.drawChange(dst, before, after)
	if before.Letter == "" && after.Letter == "" {
		return regions
	}
	s.stage.Paint(dst, letterArea)
	s.drawLetter(dst, &after)
	return append(regions, letterArea)
}

func (s *Screen) drawChange(dst *image.RGBA, before, after View) []image.Rectangle {
	s.damage = s.damage[:0]
	if before.over() && after.over() {
		return s.drawOver(dst, &before, &after)
	}
	if before.over() != after.over() {
		return append(s.damage, s.Draw(dst, after))
	}
	if (before.Typing == nil) != (after.Typing == nil) || before.row() != after.row() || before.State != after.State && after.Typing == nil {
		return append(s.damage, s.Draw(dst, after))
	}
	if after.Typing != nil {
		return s.drawTyping(dst, &before, &after)
	}
	s.follow(&after)
	area := heroArea(&after)
	s.stage.Paint(dst, area)
	s.drawHero(dst, &after)
	s.damage = append(s.damage, area)
	if after.shelf() {
		if bar := s.bar(&after); !bar.Empty() {
			s.stage.Paint(dst, bar)
			s.drawBar(dst, &after)
			s.damage = append(s.damage, bar)
		}
		first, end := after.window()
		if old, _ := before.window(); old != first {
			s.stage.Paint(dst, after.strip())
			for i := first; i < end; i++ {
				s.drawItem(dst, &after, i)
			}
			s.damage = append(s.damage, after.strip())
		} else {
			row := after.row()
			was, is := before.Place.at[row], after.Place.at[row]
			if was != is {
				s.damage = append(s.damage, s.renewItem(dst, &after, was))
			}
			s.damage = append(s.damage, s.renewItem(dst, &after, is))
		}
	}
	if before.Place.Search != after.Place.Search || before.Header != after.Header {
		s.damage = append(s.damage, s.drawSearch(dst, &after))
	}
	if before.Place.Search != after.Place.Search || before.Header != after.Header || before.open() != after.open() ||
		after.row() == Games && before.FirstLine(before.Place) != after.FirstLine(after.Place) {
		s.damage = append(s.damage, hints.DrawOn(dst, s.hero.Regular, theme.EventInk, keys(&after)))
	}
	return s.damage
}

// Grow shows a longer list in which the selection kept its place.
func (s *Screen) Grow(dst *image.RGBA, before, after View) []image.Rectangle {
	if after.over() {
		return s.DrawChange(dst, before, after)
	}
	s.damage = s.damage[:0]
	from, _ := before.loaded(Games)
	old, first := before.window()
	now, end := after.window()
	if after.row() != Games || before.row() != Games || before.selected().Key != after.selected().Key || after.selected().Key == MoreKey || old != now ||
		s.bar(&before).Empty() != s.bar(&after).Empty() || before.total(Games) != after.total(Games) || before.Notice != after.Notice {
		return append(s.damage, s.Draw(dst, after))
	}
	s.layout(&after)
	s.lookAhead(&after)
	if bar := s.bar(&after); lines(len(before.Rows[Games])) != lines(len(after.Rows[Games])) {
		s.stage.Paint(dst, bar)
		s.drawBar(dst, &after)
		s.damage = append(s.damage, bar)
	}
	for i := from; i < max(first, end); i++ {
		if i < end {
			s.damage = append(s.damage, s.renewItem(dst, &after, i))
		} else {
			area := after.place(i - now).Inset(-ringReach)
			s.stage.Paint(dst, area)
			s.damage = append(s.damage, area)
		}
	}
	return s.damage
}

// DrawArt shows box art that has just arrived.
func (s *Screen) DrawArt(dst *image.RGBA, view View, art string) []image.Rectangle {
	s.damage = s.damage[:0]
	row, renewed := view.row(), -1
	if view.over() {
		first, end := view.window()
		for i := first; i < end; i++ {
			if area := view.place(i - first).Intersect(view.shelfBelow()); view.Rows[row][i].Art == art {
				s.stage.Paint(dst, area)
				s.drawBelow(dst, &view, area)
				s.damage = append(s.damage, area)
			}
		}
		s.lookAhead(&view)
		return s.damage
	}
	if view.Typing == nil && view.selected().Art == art {
		s.DrawChange(dst, view, view)
		renewed = view.Place.at[row]
	}
	// The other save of the game shows the same art.
	first, end := view.window()
	for i := first; i < end; i++ {
		if i != renewed && view.Rows[row][i].Art == art {
			s.damage = append(s.damage, s.renewItem(dst, &view, i))
		}
	}
	s.lookAhead(&view) // a neighbour can have new colours
	return s.damage
}

// DrawTime replaces the clock.
func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := s.clockArea()
	s.stage.Paint(dst, area)
	s.drawClock(dst, now)
	return area
}

func (s *Screen) drawSearch(dst *image.RGBA, view *View) image.Rectangle {
	if s.dated {
		return image.Rectangle{}
	}
	return headersearch.Draw(dst, view.Place.Search && view.Header == NoButton)
}

func heroArea(view *View) image.Rectangle {
	bottom := theme.GameHeroBottom
	switch {
	case view.over():
		bottom = theme.GameGridTop - ringReach
	case view.row() == Games, view.Typing != nil:
		bottom = view.strip().Min.Y
	}
	// A letter can reach a little to the left of its line.
	return image.Rect(theme.Left-theme.GameTilePad, theme.HeaderBaseline+theme.HeaderSpacing, theme.Left+theme.EventTextWidth, bottom)
}

// meta is the line above the title.
func (v *View) meta() string {
	if v.over() {
		return v.groupMeta()
	}
	row := v.row()
	at, count := v.Place.at[row]+1, len(v.Rows[row])
	loaded, more := v.loaded(row)
	last := more && at == count
	switch row {
	case Recent, Consoles:
		name := headings[Recent]
		if row == Consoles {
			name = "Console"
		}
		if count > 1 {
			return fmt.Sprintf("%s %d of %d", name, at, count)
		}
		return name
	case Games:
		name := v.Name
		if v.Groups != nil {
			name = v.Groups[v.Group].Name
		}
		if last {
			return fmt.Sprintf("%s, %s of %s loaded", name, Number(loaded), v.total(row))
		}
		return fmt.Sprintf("%s, %s of %s", name, Number(at), v.total(row))
	case Matches:
		if last {
			return fmt.Sprintf("%d matches loaded", loaded)
		}
		if more || v.More {
			return fmt.Sprintf("Match %d", at) // the heading says that there are more
		}
		return fmt.Sprintf("Match %d of %s", at, v.total(row))
	}
	if v.Name != "" && v.Name != v.selected().Title {
		return v.Name
	}
	return "Games"
}

// named says that the title has the size of all console names.
func (v *View) named() bool {
	row := v.row()
	return row == Consoles || row == Choices && v.Name != "" && v.selected().Headline == ""
}

func (s *Screen) drawHero(dst *image.RGBA, view *View) {
	if view.Typing != nil {
		s.drawKeyboard(dst, view)
		return
	}
	if view.over() {
		s.drawGroup(dst, view)
		return
	}
	item, accent, row := view.selected(), view.accent(), view.row()
	y := theme.EventMetaY
	s.hero.Meta(dst, image.Pt(theme.Left, y), accent, s.fitMeta(view.meta()))
	title := item.Headline
	if title == "" {
		title = item.Title
	}
	size, lead, lines := s.title(title, view)
	y += theme.EventTitleLead + size + (len(lines)-1)*lead
	if view.named() {
		// The last line is the same for all, and so is what follows it.
		y = theme.EventMetaY + theme.EventTitleLead + s.nameSize
	}
	drop := 0
	if view.named() && len(lines) > 1 {
		drop = theme.GameNameDrop
	}
	for i, line := range lines {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, y+drop-(len(lines)-1-i)*lead), size, theme.Text, line)
	}
	if row == Games {
		if view.Notice != "" {
			s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+theme.GameGridNote), theme.MinText, theme.EventNote,
				hero.Fit(s.hero.Regular, theme.MinText, theme.EventTextWidth, view.Notice))
		}
		return
	}
	if item.Detail != "" && (item.Headline == "" || item.Action == "") {
		if y += theme.EventDetailGap; len(lines) > 1 && !view.named() {
			y += theme.GameDetailTight - theme.EventDetailGap
		}
		s.hero.Regular.Draw(dst, image.Pt(theme.Left, y), theme.SummarySize, theme.EventMuted,
			hero.Fit(s.hero.Regular, theme.SummarySize, theme.EventTextWidth, item.Detail))
	}
	note, icon, inset := item.Note, gamescene.ClockIcon, theme.EventNoteInset
	switch row {
	case Recent:
		icon = gamescene.SaveIcon
	case Matches:
		icon = gamescene.SearchIcon
	}
	if view.Notice != "" {
		note, inset = view.Notice, 0
	}
	if note != "" {
		y += theme.GameNoteGap
		if inset > 0 {
			middle := image.Pt(theme.Left+theme.EventNoteIcon/2, y-theme.MinText/3)
			s.stencil.Draw(dst, dst.Rect, icon, middle, theme.EventNoteIcon, 0, theme.EventNote, theme.EventNote)
		}
		s.hero.Regular.Draw(dst, image.Pt(theme.Left+inset, y), theme.MinText, theme.EventNote,
			hero.Fit(s.hero.Regular, theme.MinText, theme.EventTextWidth-inset, note))
	}
	if item.Action == "" {
		return
	}
	_, middle, ink := s.hero.Button(dst, image.Pt(theme.Left, y+theme.EventActionGap), accent, view.onRow(), item.Action)
	s.stencil.Draw(dst, dst.Rect, gamescene.ArrowIcon, middle, theme.EventActionIcon, 0, ink, ink)
}

// title gives the consoles one size. Only a name that does not fit goes smaller.
func (s *Screen) title(name string, view *View) (size, lead int, lines []string) {
	if view.row() == Games {
		return s.hero.Title(name, theme.GameListTitles, theme.GameTitleLines)
	}
	if !view.named() {
		return s.hero.Title(name, theme.EventTitleSizes, theme.GameTitleLines)
	}
	for _, option := range theme.EventTitleSizes {
		if size = option.Size; size <= s.nameSize && s.hero.Bold.Reach(size, name) <= theme.EventTextWidth {
			return size, 0, []string{name}
		}
	}
	return theme.GameNameSmall, theme.GameNameLine, hero.Wrap(s.hero.Bold, theme.GameNameSmall, theme.EventTextWidth, 2, name)
}

// fitMeta keeps the spaced capitals within the text, also for a long console name.
func (s *Screen) fitMeta(label string) string {
	letters := []rune(strings.ToUpper(label))
	for end := len(letters); end > 0; end-- {
		short := string(letters[:end])
		if end < len(letters) {
			short += "…"
		}
		if s.hero.MetaWidth(short) <= theme.EventTextWidth {
			return short
		}
	}
	return ""
}

func keys(view *View) []hints.Hint {
	row := view.row()
	below := "Games"
	if row < Choices {
		below = headings[row]
	}
	if row == Matches {
		return searchHints(view)
	}
	if view.over() {
		below = "Categories"
	}
	down := hints.Hint{Key: "Down or Back", Action: below}
	next := "Home"
	if view.Settings {
		next = "Settings"
	}
	switch {
	case view.Header == AtSettings:
		return []hints.Hint{{Key: "OK", Action: "Settings"}, {Key: "Left", Action: "Search"}, {Key: "Right", Action: "Home"}, down}
	case view.Header == AtHome && view.Settings:
		return []hints.Hint{{Key: "OK", Action: "Home"}, {Key: "Left", Action: "Settings"}, down}
	case view.Header == AtHome:
		return []hints.Hint{{Key: "OK", Action: "Home"}, {Key: "Left", Action: "Search"}, down}
	case view.Place.Search:
		return []hints.Hint{{Key: "OK", Action: "Search"}, {Key: "Right", Action: next}, down}
	}
	if view.over() {
		return groupHints(view)
	}
	var all []hints.Hint
	if row == Games && len(view.Rows[row]) > 1 {
		all = append(all, hints.Hint{Key: "Arrows", Action: "Browse"})
	} else if len(view.Rows[row]) > 1 {
		all = append(all, hints.Hint{Key: "Left and Right", Action: "Browse"})
	}
	up, back := hints.Hint{Key: "Up", Action: "Search"}, hints.Hint{Key: "Back", Action: "Return"}
	if view.Surprises() {
		up.Action = surprise
	}
	if len(view.Groups) > 1 {
		up.Action, back.Action = "Categories", "Categories"
	}
	other, lower, ok := view.Other(view.Place)
	switch {
	case ok && lower:
		all = append(all, hints.Hint{Key: "Down", Action: headings[other]})
	case ok:
		up.Action = headings[other]
	}
	if row != Games || view.FirstLine(view.Place) {
		all = append(all, up)
	} else if view.ByLetter() && view.selected().Key != MoreKey {
		all = append(all, hints.Hint{Key: "Hold Down", Action: "Next letter"})
	}
	if view.selected().Action != "" {
		all = append(all, hints.Hint{Key: "OK", Action: view.open()})
	}
	return append(all, back)
}
