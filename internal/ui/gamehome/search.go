package gamehome

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

// Typing is a search while the keyboard has the remote. The matches so far are
// in the state.
type Typing struct {
	Scope, Query string
	Key          int
	// Status and Hint stand in the place of the matches.
	Status, Hint string
}

func (s *Screen) drawKeyboard(dst *image.RGBA, view *View) {
	accent := view.accent()
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), accent, s.fitMeta("Search "+view.Typing.Scope))
	s.drawField(dst, view)
	for i := range searchkeys.Count {
		s.drawKey(dst, view, i)
	}
}

func fieldArea() image.Rectangle {
	return image.Rect(theme.Left, theme.GameFieldTop, theme.Left+theme.SearchWidth, theme.GameFieldTop+theme.GameFieldHeight)
}

func (s *Screen) drawField(dst *image.RGBA, view *View) {
	area := fieldArea()
	paint.Outlined(dst, area, theme.GameFieldRadius, theme.GameFieldEdge, theme.EventCardEdge, theme.EventCard)
	inner, middle := area.Inset(theme.GameFieldPad), (area.Min.Y+area.Max.Y)/2
	line := func(size int) int { return s.hero.Regular.CenteredBaseline(size, middle, "R") }
	if count, _ := view.loaded(Matches); count > 0 {
		label := view.Found()
		inner.Max.X -= s.hero.Regular.Width(theme.MinText, label)
		s.hero.Regular.Draw(dst, image.Pt(inner.Max.X, line(theme.MinText)), theme.MinText, theme.EventMuted, label)
		inner.Max.X -= theme.GameFieldPad
	}
	query := view.Typing.Query
	if query == "" {
		s.hero.Regular.Draw(dst, image.Pt(inner.Min.X, line(theme.GameFieldText)), theme.GameFieldText, theme.EventMuted, "Type a title")
		return
	}
	// The end of a long query matters, since that is where the next letter goes.
	room := inner.Dx() - 2*theme.GameCaretWidth
	for letters := []rune(query); len(letters) > 1 && s.hero.Bold.Reach(theme.GameFieldText, query) > room; {
		letters = letters[1:]
		query = "…" + string(letters)
	}
	s.hero.Bold.Draw(dst, image.Pt(inner.Min.X, line(theme.GameFieldText)), theme.GameFieldText, theme.Text, query)
	x := inner.Min.X + s.hero.Bold.Reach(theme.GameFieldText, query) + theme.GameCaretWidth
	top := middle - theme.GameCaretHeight/2
	paint.Fill(dst, image.Rect(x, top, x+theme.GameCaretWidth, top+theme.GameCaretHeight), view.accent())
}

func (s *Screen) drawKey(dst *image.RGBA, view *View, index int) image.Rectangle {
	area := searchkeys.Rect(index, theme.GameKeyTop)
	border, edge, fill, fonts := 1, theme.EventCardEdge, theme.EventCard, s.hero.Regular
	if index == view.Typing.Key && view.Header == NoButton {
		accent := view.accent()
		border, edge, fill, fonts = theme.EventCardBorder, accent, blend(theme.EventCard, accent, theme.GameKeyTint), s.hero.Bold
	}
	paint.Outlined(dst, area, theme.GameTileRadius, border, edge, fill)
	label := searchkeys.Key(index)
	at := image.Pt((area.Min.X+area.Max.X-fonts.Width(theme.GameKeyText, label))/2, fonts.CenteredBaseline(theme.GameKeyText, (area.Min.Y+area.Max.Y)/2, "R"))
	fonts.Draw(dst, at, theme.GameKeyText, theme.Text, label)
	return area
}

// drawStatus writes in the place of the matches when there are none.
func (s *Screen) drawStatus(dst *image.RGBA, view *View) {
	if view.Typing == nil || len(view.Rows[Matches]) > 0 {
		return
	}
	width := theme.Right - theme.Left
	s.hero.Bold.Draw(dst, image.Pt(theme.Left, theme.GameStatusY), theme.BrowserLabelSize, theme.Text,
		hero.Fit(s.hero.Bold, theme.BrowserLabelSize, width, view.Typing.Status))
	s.hero.Regular.Draw(dst, image.Pt(theme.Left, theme.GameStatusY+theme.GameStatusLine), theme.MinText, theme.EventMuted,
		hero.Fit(s.hero.Regular, theme.MinText, width, view.Typing.Hint))
}

// drawTyping shows a key press or an answer while the keyboard has the remote.
func (s *Screen) drawTyping(dst *image.RGBA, before, after *View) []image.Rectangle {
	was, is := before.Typing, after.Typing
	s.follow(after)
	if was.Query != is.Query || before.State != after.State {
		s.drawField(dst, after)
		s.damage = append(s.damage, fieldArea())
	}
	if was.Key != is.Key || before.Header != after.Header {
		for _, key := range [...]int{was.Key, is.Key} {
			s.stage.Paint(dst, searchkeys.Rect(key, theme.GameKeyTop))
			s.damage = append(s.damage, s.drawKey(dst, after, key))
			if was.Key == is.Key {
				break
			}
		}
	}
	if before.State != after.State || was.Status != is.Status || was.Hint != is.Hint {
		bar, strip := s.bar(after), after.strip()
		s.stage.Paint(dst, bar)
		s.drawBar(dst, after)
		s.stage.Paint(dst, strip)
		first, end := after.window()
		for i := first; i < end; i++ {
			s.drawItem(dst, after, i)
		}
		s.drawStatus(dst, after)
		s.damage = append(s.damage, bar, strip)
	}
	if before.Header != after.Header || len(before.Rows[Matches]) == 0 != (len(after.Rows[Matches]) == 0) {
		s.damage = append(s.damage, hints.DrawOn(dst, s.hero.Regular, theme.EventInk, keys(after)))
	}
	return s.damage
}

func searchHints(view *View) []hints.Hint {
	down := hints.Hint{Key: "Down or Back", Action: "Keyboard"}
	back := hints.Hint{Key: "Back", Action: "Return"}
	switch {
	case view.Header == AtSettings:
		return []hints.Hint{{Key: "OK", Action: "Settings"}, {Key: "Right", Action: "Home"}, down}
	case view.Header == AtHome && view.Settings:
		return []hints.Hint{{Key: "OK", Action: "Home"}, {Key: "Left", Action: "Settings"}, down}
	case view.Header == AtHome:
		return []hints.Hint{{Key: "OK", Action: "Home"}, down}
	case view.Typing == nil && view.selected().Action == "":
		return []hints.Hint{{Key: "Left and Right", Action: "Browse"}, {Key: "Up", Action: "Keyboard"}, back}
	case view.Typing == nil:
		return []hints.Hint{{Key: "Left and Right", Action: "Browse"}, {Key: "Up", Action: "Keyboard"}, {Key: "OK", Action: view.open()}, back}
	case len(view.Rows[Matches]) > 0:
		return []hints.Hint{{Key: "OK", Action: "Choose key"}, {Key: "Down", Action: "Matches"}, back}
	}
	return []hints.Hint{{Key: "OK", Action: "Choose key"}, back}
}

// open is what OK does with the selection.
func (v *View) open() string {
	switch item := v.selected(); {
	case item.Key == MoreKey:
		return "Load more"
	case item.Headline != "":
		return item.Action
	}
	return "Open"
}
