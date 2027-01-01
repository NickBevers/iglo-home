package gamepage

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/dialog"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type Screen struct {
	hero    hero.Type
	stage   *gamescene.Stage
	subject *Subject // the game whose scene is on the stage
	stencil gamescene.Stencil
	covered []image.Rectangle
	damage  []image.Rectangle
}

func New() (*Screen, error) {
	shared, err := hero.New()
	return &Screen{hero: shared}, err
}

// Draw replaces the whole page. The stage may come from the page before, with
// its scene still running.
func (s *Screen) Draw(dst *image.RGBA, stage *gamescene.Stage, view View) image.Rectangle {
	opens := s.stage != stage || s.subject != view.Subject
	s.stage, s.subject = stage, view.Subject
	s.layout(&view)
	stage.Select(view.Look, view.Now, view.Animated)
	if opens && stage.Waiting() {
		// The page before was on its way to this scene. A game never opens in
		// the colours of another one.
		stage.Cut(view.Look, view.Now)
	}
	stage.Paint(dst, dst.Rect)
	s.drawHeader(dst, &view)
	if view.Words != nil {
		s.drawWords(dst, &view)
	} else if view.Apps {
		s.drawAppsHead(dst, &view)
		s.drawApps(dst, &view)
	} else if view.List == "" {
		s.drawGame(dst, &view)
		s.drawCards(dst, &view)
	} else {
		s.drawListHead(dst, &view)
		s.drawRows(dst, &view)
	}
	s.drawHints(dst, &view)
	if view.Dialog != nil {
		if view.Chrome != nil {
			view.Chrome()
		}
		dialog.Dim(dst)
		plan := s.plan(&view)
		plan.Draw(dst)
		if len(view.Dialog.Buttons) > 0 {
			s.drawButtons(dst, &view, plan.Box)
		}
	}
	return dst.Rect
}

// layout tells the stage where text and cards are.
func (s *Screen) layout(view *View) {
	shelf := theme.Height
	if view.Apps || view.Words != nil && view.Words.Waits {
		if view.Starting == NotStarting {
			shelf = view.tiles().Min.Y
		}
	} else if view.Words != nil {
		// Only text, and that ends where the scene begins.
	} else if view.List == "" && len(view.Items) > 0 && !view.alone() {
		shelf = view.place(0).Min.Y
	}
	header := topbar.SectionTimeBounds()
	header.Min.X = 0 // with the name of the console
	s.covered = append(s.covered[:0], image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, theme.Height), header)
	if view.List == "" && view.Art != nil {
		s.covered = append(s.covered, view.artArea())
	}
	if view.Apps && view.Starting != NotStarting {
		s.covered = append(s.covered, view.app(view.selected()))
	}
	s.stage.Layout(shelf, s.covered)
}

// Waiting says that the scene does not have the colours of the box art yet.
func (s *Screen) Waiting() bool { return s.stage != nil && s.stage.Waiting() }

// Advance draws the next frame of what moves. The regions are valid until the
// next call. When page is true the page has to be drawn again in full.
func (s *Screen) Advance(dst *image.RGBA, now time.Time) (regions []image.Rectangle, page bool) {
	return s.stage.Tick(dst, now)
}

// DrawChange shows a move of the remote on the page that is on screen.
func (s *Screen) DrawChange(dst *image.RGBA, before, after View) []image.Rectangle {
	s.damage = s.damage[:0]
	if after.Dialog != nil {
		return append(s.damage, s.drawButtons(dst, &after, s.plan(&after).Box))
	}
	if after.Apps {
		return s.changeApps(dst, &before, &after)
	}
	if after.Words != nil {
		return append(s.damage, s.drawWordsButton(dst, &after), s.drawHints(dst, &after))
	}
	if after.List == "" && before.Step != after.Step {
		area := after.cards()
		if after.alone() {
			// The scene gets the room of the cards, and all of it is new there.
			s.layout(&after)
			area = image.Rect(0, area.Min.Y-theme.EventScale, theme.Width, theme.HintTop)
			line := s.detailArea(&after)
			s.stage.Paint(dst, line)
			if after.HasVersions() {
				s.drawVersionNote(dst, &after, line.Min.Y+theme.SummarySize)
			}
			s.damage = append(s.damage, line)
		}
		s.stage.Paint(dst, area)
		s.drawCards(dst, &after)
		s.damage = append(s.damage, area)
	} else if before.First != after.First || before.Step != after.Step {
		area := after.strip()
		s.stage.Paint(dst, area)
		s.drawRows(dst, &after)
		s.damage = append(s.damage, area)
	} else if len(after.Items) > 0 {
		if before.Focus != after.Focus {
			s.damage = append(s.damage, s.renew(dst, &after, before.Focus))
		}
		s.damage = append(s.damage, s.renew(dst, &after, after.Focus))
	}
	if after.List != "" && (before.Focus != after.Focus || before.Step != after.Step) {
		// Text can reach a little to the left of its line.
		area := image.Rect(theme.Left-theme.GameTilePad, theme.GameListLineTop, theme.Left+theme.EventTextWidth, after.listTop())
		s.stage.Paint(dst, area)
		s.drawListLine(dst, &after)
		s.damage = append(s.damage, area)
	}
	return append(s.damage, s.drawHints(dst, &after))
}

func (s *Screen) renew(dst *image.RGBA, view *View, index int) image.Rectangle {
	if index == len(view.Items) {
		area := s.versionArea(view)
		s.stage.Paint(dst, area)
		s.drawVersion(dst, view)
		return area
	}
	area := view.place(index)
	s.stage.Paint(dst, area)
	if view.List == "" {
		s.drawCard(dst, view, index)
	} else {
		s.drawRow(dst, view, index)
	}
	return area
}

// DrawTime replaces the clock on a page without a dialog.
func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := topbar.SectionTimeBounds()
	s.stage.Paint(dst, area)
	topbar.WriteSectionTime(dst, s.hero.Regular, now)
	return area
}

func (s *Screen) drawHeader(dst *image.RGBA, view *View) {
	name := view.List
	if name == "" {
		name = view.Console
	}
	pages := []string{view.Section}
	if name != "" {
		used := topbar.LocationWidth(s.hero.Regular, view.Section)
		room := topbar.SectionTimeBounds().Min.X - theme.GamePageHeadGap - theme.Left - used
		pages = append(pages, hero.Fit(s.hero.Regular, theme.HeaderSize, room, name))
	}
	topbar.WriteLocation(dst, s.hero.Regular, pages...)
	topbar.WriteSectionTime(dst, s.hero.Regular, view.Now)
}

// place is a card or a row on screen.
func (v *View) place(index int) image.Rectangle {
	if v.List != "" {
		at := image.Pt(theme.Left, v.listTop()+(index-v.First)*theme.GameListRow)
		return image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.EventTextWidth, theme.GameListRowHeight))}
	}
	// The main save can get a second row with the answer of the service. Start
	// has its place for that from the beginning, so it never jumps.
	top := theme.GamePageCards + index/theme.GamePageColumns*theme.GamePageRow
	if v.EventSave || v.Problem != nil {
		top += theme.GamePageRow
	}
	at := image.Pt(theme.Left+index%theme.GamePageColumns*(theme.EventCardWidth+theme.EventCardGap), top)
	size := image.Pt(theme.EventCardWidth, theme.EventCardHeight)
	if v.Starting != NotStarting && index == v.selected() && index%theme.GamePageColumns == 0 {
		// It grows to the width of the title when the card beside it has gone.
		steps := max(0, v.Step-theme.GamePageColumns+1)
		size.X += (theme.EventTextWidth - theme.EventCardWidth) * steps / (theme.GameStartSteps - theme.GamePageColumns + 1)
	}
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

func (v *View) listTop() int {
	return theme.GameListTop + (theme.GameListRows-v.rows())*theme.GameListRow
}

// The box art stands above the right edge of the cards.
func (v *View) artArea() image.Rectangle {
	size := v.Art.Size()
	at := image.Pt(theme.Right-size.X, theme.GamePageArtTop)
	return image.Rectangle{Min: at, Max: at.Add(size)}.Inset(-theme.GamePageArtRing)
}

func (s *Screen) drawGame(dst *image.RGBA, view *View) {
	meta := view.Console
	if view.EventSave {
		meta = strings.TrimPrefix(meta+", event save", ", ")
	}
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), view.accent(), s.fitMeta(meta))
	size, lead, lines := s.hero.Title(view.Title, theme.EventTitleSizes, theme.GameTitleLines)
	y := theme.EventMetaY + theme.EventTitleLead + size
	for i, line := range lines {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, y+i*lead), size, theme.Text, line)
	}
	y += (len(lines) - 1) * lead
	if view.Problem != nil {
		s.drawProblem(dst, y+theme.GameProblemGap, view.Problem)
		s.drawArt(dst, view)
		return
	}
	y += detailGap(view, len(lines))
	if view.HasVersions() {
		s.drawVersion(dst, view)
		s.drawVersionNote(dst, view, y)
		s.drawArt(dst, view)
		return
	}
	s.drawDetail(dst, view, y, theme.SummarySize, theme.EventTextWidth)
	note := view.Note
	if view.EventSave {
		note = "Your main save stays as it is."
	}
	if note != "" {
		y += theme.GamePageNoteGap
		s.drawNote(dst, y, note)
	}
	if view.Notice != "" {
		for i, line := range hero.Wrap(s.hero.Regular, theme.MinText, theme.EventTextWidth, 2, view.Notice) {
			s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+theme.GamePageNoteGap+i*theme.GamePageNoticeLine), theme.MinText, theme.Pending, line)
		}
	}
	s.drawArt(dst, view)
}

func (s *Screen) drawProblem(dst *image.RGBA, y int, problem *Problem) {
	for i, line := range hero.Wrap(s.hero.Bold, theme.GameProblemSize, theme.EventTextWidth, 2, problem.Headline) {
		if i > 0 {
			y += theme.GameProblemLead
		}
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, y), theme.GameProblemSize, theme.Pending, line)
	}
	y += theme.GameProblemText
	for i, line := range hero.Wrap(s.hero.Regular, theme.GameProblemTextSize, theme.EventTextWidth, 2, problem.Text) {
		s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GameProblemTextLead), theme.GameProblemTextSize, theme.EventNote, line)
	}
}

// detailGap is from the last line of the title to the line under it.
func detailGap(view *View, lines int) int {
	switch {
	case view.HasVersions():
		return theme.GameVersionNote
	case lines > 1:
		return theme.GamePageDetailPair
	}
	return theme.GamePageDetailGap
}

// detailArea is where that line stands.
func (s *Screen) detailArea(view *View) image.Rectangle {
	size, lead, lines := s.hero.Title(view.Title, theme.EventTitleSizes, theme.GameTitleLines)
	y := theme.EventMetaY + theme.EventTitleLead + size + (len(lines)-1)*lead + detailGap(view, len(lines))
	return image.Rect(theme.Left-theme.GameTilePad, y-theme.SummarySize, theme.Left+theme.EventTextWidth, y+theme.SummarySize/2)
}

const saveFirst = "Save in the game before you stop."

// drawDetail writes the line under the title. Before a game it gives way to the
// one thing to know.
func (s *Screen) drawDetail(dst *image.RGBA, view *View, y, size, room int) {
	ink, line := theme.EventMuted, view.Detail
	switch {
	case view.Starting == Handover:
		s.drawNote(dst, y, saveFirst)
		return
	case view.List == "" && view.alone():
		return
	case view.Said != "":
		ink, line = theme.EventNote, view.Said
	}
	s.hero.Regular.Draw(dst, image.Pt(theme.Left, y), size, ink, hero.Fit(s.hero.Regular, size, room, line))
}

// drawNote writes one line about saves.
func (s *Screen) drawNote(dst *image.RGBA, y int, note string) {
	middle := image.Pt(theme.Left+theme.EventNoteIcon/2, y-theme.MinText/3)
	s.stencil.Draw(dst, dst.Rect, gamescene.SaveIcon, middle, theme.EventNoteIcon, 0, theme.EventNote, theme.EventNote)
	s.hero.Regular.Draw(dst, image.Pt(theme.Left+theme.EventNoteInset, y), theme.MinText, theme.EventNote,
		hero.Fit(s.hero.Regular, theme.MinText, theme.EventTextWidth-theme.EventNoteInset, note))
}

func (s *Screen) versionLabel(view *View) string {
	return hero.Fit(s.hero.Bold, theme.EventLabelSize, theme.GameVersionRoom, view.Version)
}

func (s *Screen) versionAt(view *View) image.Point {
	size, lead, lines := s.hero.Title(view.Title, theme.EventTitleSizes, theme.GameTitleLines)
	return image.Pt(theme.Left, theme.EventMetaY+theme.EventTitleLead+size+(len(lines)-1)*lead+theme.GameVersionButton)
}

func (s *Screen) versionArea(view *View) image.Rectangle {
	return s.hero.QuietArea(s.versionAt(view), s.versionLabel(view), view.Versions)
}

// drawVersion draws the button that leads to the versions.
func (s *Screen) drawVersion(dst *image.RGBA, view *View) {
	_, middle, ink := s.hero.Quiet(dst, s.versionAt(view), view.accent(), view.onVersions() && view.focused(), s.versionLabel(view), view.Versions)
	s.stencil.Draw(dst, dst.Rect, gamescene.VersionsIcon, middle, theme.GameQuietIcon, 0, ink, ink)
}

// drawVersionNote writes an error, or what the player should know of the saves,
// or else what the page is doing.
func (s *Screen) drawVersionNote(dst *image.RGBA, view *View, y int) {
	switch {
	case view.Notice != "":
		for i, line := range hero.Wrap(s.hero.Regular, theme.MinText, theme.EventTextWidth, 2, view.Notice) {
			s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GamePageNoticeLine), theme.MinText, theme.Pending, line)
		}
	case view.Note != "" && view.Starting != Handover && view.Said == "":
		s.drawNote(dst, y, view.Note)
	default:
		s.drawDetail(dst, view, y, theme.MinText, theme.EventTextWidth)
	}
}

func (s *Screen) drawArt(dst *image.RGBA, view *View) {
	if view.Art != nil {
		area := view.artArea()
		paint.Rounded(dst, area, theme.GamePageArtRadius+theme.GamePageArtRing, theme.EventInk)
		view.Art.Draw(dst, area.Inset(theme.GamePageArtRing).Min)
	}
}

// fitMeta shortens small capitals to the width of the text.
func (s *Screen) fitMeta(label string) string {
	if label = strings.ToUpper(label); s.hero.MetaWidth(label) <= theme.EventTextWidth {
		return label
	}
	letters := []rune(label)
	for len(letters) > 1 {
		letters = letters[:len(letters)-1]
		if short := strings.TrimSpace(string(letters)) + "…"; s.hero.MetaWidth(short) <= theme.EventTextWidth {
			return short
		}
	}
	return string(letters)
}

// tone gives the border and the fill of an item.
func (v *View) tone(index int) (border int, edge, fill color.RGBA) {
	switch {
	case index != v.selected():
		return 1, theme.EventCardEdge, theme.EventCard
	case !v.focused():
		return 1, theme.EventMuted, blend(theme.EventCard, v.accent(), theme.GameCardRest)
	case v.Starting == Handover:
		return 2, blend(theme.EventCard, v.accent(), theme.GameCardHeld), blend(theme.EventCard, v.accent(), theme.GameCardTint)
	}
	return theme.EventCardBorder, v.accent(), blend(theme.EventCard, v.accent(), theme.GameCardTint)
}

// cards has all cards of the page of a game.
func (v *View) cards() (area image.Rectangle) {
	for i := range v.Items {
		area = area.Union(v.place(i))
	}
	return area
}

func (s *Screen) drawCards(dst *image.RGBA, view *View) {
	for i := range view.Items {
		if view.stays(i) {
			s.drawCard(dst, view, i)
		}
	}
}

func (s *Screen) drawCard(dst *image.RGBA, view *View, index int) {
	card, item := view.place(index), view.item(index)
	border, edge, fill := view.tone(index)
	paint.Outlined(dst, card, theme.EventCardRadius, border, edge, fill)
	middle := image.Pt(card.Min.X+theme.EventCardPad+theme.EventCardIcon/2, (card.Min.Y+card.Max.Y)/2)
	tilt := gamescene.Tilt
	if item.Icon == gamescene.StartIcon {
		tilt = 0
	}
	s.stencil.Draw(dst, card, item.Icon, middle, theme.EventCardIcon, tilt, view.accent(), theme.GameIconMark)
	s.hero.CardText(dst, card, item.Name, item.Detail)
}

// strip has all rows and the arrow below them.
func (v *View) strip() image.Rectangle {
	return image.Rect(theme.Left, v.listTop(), theme.Left+theme.EventTextWidth, theme.GameListBelow+2*theme.GameListArrow)
}

func (s *Screen) drawListHead(dst *image.RGBA, view *View) {
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), view.accent(), s.fitMeta(view.Title))
	s.hero.Bold.Draw(dst, image.Pt(theme.Left, theme.GameListTitleY), theme.GameListTitle, theme.Text, view.List)
	s.drawListLine(dst, view)
}

// drawListLine writes the line under the heading and the count.
func (s *Screen) drawListLine(dst *image.RGBA, view *View) {
	room := theme.EventTextWidth
	if len(view.Items) > theme.GameListRows {
		count := fmt.Sprintf("%d of %d", view.selected()+1, len(view.Items))
		width := s.hero.Regular.Width(theme.MinText, count)
		s.hero.Regular.Draw(dst, image.Pt(theme.Left+theme.EventTextWidth-width, theme.GameListDetailY), theme.MinText, theme.EventMuted, count)
		room -= width + theme.GameListCountMargin
	}
	y := theme.GameListDetailY
	if view.Detail != "" {
		s.drawDetail(dst, view, y, theme.SummarySize, room)
		y += theme.GameListNoticeGap
	}
	if view.Notice != "" {
		for i, line := range hero.Wrap(s.hero.Regular, theme.MinText, theme.EventTextWidth, 2, view.Notice) {
			s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GamePageNoticeLine), theme.MinText, theme.Pending, line)
		}
	}
	s.drawArrow(dst, view, view.listTop()-theme.GameListAbove, view.First > 0 && !view.alone())
}

// drawArrow shows that more rows wait above or below.
func (s *Screen) drawArrow(dst *image.RGBA, view *View, y int, shown bool) {
	if !shown {
		return
	}
	x, side := theme.Left+theme.EventTextWidth/2, theme.GameListArrow
	tip := side / 2
	if y < view.listTop() {
		tip = -tip
	}
	for _, end := range [...]int{x - side, x + side} {
		paint.Stroke(dst, image.Pt(end, y-tip), image.Pt(x, y+tip), theme.EventCardBorder, view.accent())
	}
}

func (s *Screen) drawRows(dst *image.RGBA, view *View) {
	for i := view.First; i < view.end(); i++ {
		if view.stays(i) {
			s.drawRow(dst, view, i)
		}
	}
	s.drawArrow(dst, view, theme.GameListBelow, view.end() < len(view.Items) && !view.alone())
}

func (s *Screen) drawRow(dst *image.RGBA, view *View, index int) {
	row, item := view.place(index), view.item(index)
	border, edge, fill := view.tone(index)
	paint.Outlined(dst, row, theme.GameListRadius, border, edge, fill)
	ink := view.accent()
	if index != view.selected() {
		ink = blend(theme.EventCard, ink, theme.GameListIconRest)
	}
	middle := image.Pt(row.Min.X+theme.GameListIconLeft+theme.GameListIcon/2, (row.Min.Y+row.Max.Y)/2)
	tilt := gamescene.Tilt
	if item.Icon == gamescene.StartIcon {
		tilt = 0
	}
	s.stencil.Draw(dst, row, item.Icon, middle, theme.GameListIcon, tilt, ink, theme.GameIconMark)
	left, room := row.Min.X+theme.GameListTextLeft, row.Dx()-theme.GameListTextLeft-theme.GameListTextRight
	name := row.Min.Y + theme.GameListName
	if item.Detail == "" {
		name = s.hero.Bold.CenteredBaseline(theme.EventLabelSize+2, middle.Y, "R")
	}
	when := room
	if item.Mark != "" {
		width := s.hero.Bold.Width(theme.MinText, item.Mark)
		s.hero.Bold.Draw(dst, image.Pt(row.Max.X-theme.GameListMark-width, name), theme.MinText, view.accent(), item.Mark)
		room = row.Max.X - theme.GameListMark - width - theme.GameListCountMargin - left
	}
	s.hero.Bold.Draw(dst, image.Pt(left, name), theme.EventLabelSize+2, theme.Text, hero.Fit(s.hero.Bold, theme.EventLabelSize+2, room, item.Name))
	s.hero.Regular.Draw(dst, image.Pt(left, row.Min.Y+theme.GameListWhen), theme.MinText, theme.EventMuted, hero.Fit(s.hero.Regular, theme.MinText, when, item.Detail))
}

func (s *Screen) plan(view *View) dialog.Layout {
	d := view.Dialog
	return dialog.Plan(s.hero, view.accent(), len(d.Buttons) > 0, func(w *dialog.Writer) {
		w.Meta(d.Meta)
		w.Heading(d.Heading)
		w.Paragraph(theme.EventNote, 0, d.Text)
		if d.Fact != "" {
			w.Gap(theme.EventDialogGap)
			w.Panel(d.Fact, d.Value)
		}
		if d.Error != "" {
			w.Gap(theme.EventDialogGap)
			w.Paragraph(theme.Pending, 0, d.Error)
		}
		w.Gap(theme.EventDialogGap)
	})
}

func (s *Screen) drawButtons(dst *image.RGBA, view *View, box image.Rectangle) image.Rectangle {
	return dialog.Buttons(dst, s.hero, view.accent(), box, view.Dialog.Buttons, view.Focus, view.Focus)
}

func (s *Screen) drawHints(dst *image.RGBA, view *View) image.Rectangle {
	return hints.DrawOn(dst, s.hero.Regular, theme.EventInk, keys(view))
}

func keys(view *View) []hints.Hint {
	back := hints.Hint{Key: "Back", Action: "Return"}
	if view.Words != nil && view.Words.Back != "" {
		back.Action = view.Words.Back
	}
	below := hints.Hint{Key: "Down", Action: "Choices"}
	if view.List != "" {
		below.Action = view.List
	} else if view.Apps {
		below.Action = view.Title
	} else if view.Words != nil && len(view.Items) > 0 {
		below.Action = view.Items[0].Name
	}
	onPad := hints.Hint{Key: "Hold Home", Action: "On a controller"}
	switch {
	case view.Header == AtSettings:
		return []hints.Hint{{Key: "OK", Action: "Settings"}, {Key: "Right", Action: "Home"}, below, back}
	case view.Header == AtHome && view.Settings:
		return []hints.Hint{{Key: "OK", Action: "Home"}, {Key: "Left", Action: "Settings"}, below, back}
	case view.Header == AtHome:
		return []hints.Hint{{Key: "OK", Action: "Home"}, below, back}
	case view.Starting == Handover && view.Apps:
		return []hints.Hint{{Key: "Back on the remote", Action: "Stop the app"}, onPad}
	case view.Starting == Handover:
		return []hints.Hint{{Key: "Back on the remote", Action: "Stop the game"}, onPad}
	case view.Starting == Returned:
		return []hints.Hint{back}
	case view.Starting != NotStarting:
		return []hints.Hint{{Key: "Back", Action: "Cancel"}}
	case len(view.Items) == 0 || view.Opening:
		return []hints.Hint{back}
	}
	if view.Problem != nil && len(view.Items) > 1 && !view.Apps {
		back.Action = view.Problem.Back
	}
	if view.onVersions() {
		return []hints.Hint{{Key: "OK", Action: "Choose a version"}, {Key: "Down", Action: view.Items[0].Name}, back}
	}
	var all []hints.Hint
	if len(view.Items) > 1 {
		move := hints.Hint{Key: "Arrows", Action: "Move"}
		switch {
		case view.List != "":
			move.Key = "Up and Down"
		case view.Problem != nil, view.Words != nil, view.Apps && view.lines() == 1:
			move.Key = "Left and Right"
		}
		if view.Apps {
			move = hints.Hint{Key: move.Key, Action: "Browse"}
			if view.lines() > 1 {
				move.Key = "Arrows"
			}
		}
		all = append(all, move)
	}
	if view.HasVersions() && view.selected() < theme.GamePageColumns {
		all = append(all, hints.Hint{Key: "Up", Action: "Versions"})
	}
	if action := view.action(); action != "" {
		all = append(all, hints.Hint{Key: "OK", Action: action})
	}
	return append(all, back)
}

func blend(a, b color.RGBA, part float64) color.RGBA {
	channel := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*part + .5) }
	return color.RGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: 255}
}
