package gamehome

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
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

func (s *Screen) drawField(dst *image.RGBA, view *View) {
	found := ""
	if count, _ := view.loaded(Matches); count > 0 {
		found = view.Found()
	}
	searchkeys.DrawField(dst, s.hero, view.Typing.Query, "Type a title", found, view.accent())
}

func (s *Screen) drawKey(dst *image.RGBA, view *View, index int) image.Rectangle {
	return searchkeys.DrawKey(dst, s.hero, index, index == view.Typing.Key && view.Header == NoButton, view.accent())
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
		s.damage = append(s.damage, searchkeys.FieldArea())
	}
	if was.Key != is.Key || before.Header != after.Header {
		for _, key := range [...]int{was.Key, is.Key} {
			s.stage.Paint(dst, searchkeys.KeyArea(key))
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
