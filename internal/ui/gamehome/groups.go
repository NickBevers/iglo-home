package gamehome

import (
	"fmt"
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Group is a category of the games of one console.
type Group struct {
	Key, Name string
	Detail    string // how many games, and what they have in common
	Total     int
}

// Level is where the remote is on the page of a console with categories.
type Level int

const (
	InGames Level = iota
	OnGroups
	OnSurprise // the button that opens a random game
)

// Over says that the remote is above the games.
func (s *State) Over(p Place) bool { return s.Groups != nil && p.Level != InGames }

// Surprises says that there is a random game to open.
func (s *State) Surprises() bool {
	return s.Groups != nil && s.Groups[s.Group].Total > 1 && !s.Failed
}

func (v *View) over() bool { return v.Typing == nil && v.Over(v.Place) }

type groupName struct {
	index int
	area  image.Rectangle
}

// groupNames gives the categories that fit. The row only moves when the next name
// would not be on screen.
func (s *Screen) groupNames(view *View) (shown []groupName, before, after bool) {
	width := func(i int) int {
		return s.hero.Bold.Width(theme.GameGroupText, view.Groups[i].Name) + 2*theme.GameGroupPad
	}
	const room = theme.GameGroupRight - theme.Left
	first, used := 0, -theme.GameGroupGap
	next := min(view.Group+1, len(view.Groups)-1)
	for i := range next + 1 {
		used += theme.GameGroupGap + width(i)
	}
	for ; used > room && first < view.Group; first++ {
		used -= width(first) + theme.GameGroupGap
	}
	x := theme.Left
	for i := first; i < len(view.Groups); i++ {
		end := x + width(i)
		if end > theme.GameGroupRight && i > first {
			return shown, first > 0, true
		}
		shown = append(shown, groupName{i, image.Rect(x, theme.GameGroupTop, end, theme.GameGroupTop+theme.GameGroupHeight)})
		x = end + theme.GameGroupGap
	}
	return shown, first > 0, false
}

func namesArea() image.Rectangle {
	return image.Rect(theme.Left, theme.GameGroupTop, theme.Right, theme.GameGroupTop+theme.GameGroupHeight)
}

func (s *Screen) surpriseArea() image.Rectangle {
	return s.hero.QuietArea(image.Pt(theme.Left, theme.GameSurpriseY), surprise, "")
}

const surprise = "Surprise me"

func (s *Screen) drawSurprise(dst *image.RGBA, view *View) {
	if !view.Surprises() {
		return
	}
	focused := view.Place.Level == OnSurprise && view.Header == NoButton && !view.Place.Search
	_, middle, ink := s.hero.Quiet(dst, image.Pt(theme.Left, theme.GameSurpriseY), view.accent(), focused, surprise, "")
	s.stencil.Draw(dst, dst.Rect, gamescene.DiceIcon, middle, theme.GameQuietIcon, 0, ink, ink)
}

func (s *Screen) drawNames(dst *image.RGBA, view *View) {
	if len(view.Groups) < 2 {
		return
	}
	accent := view.accent()
	shown, before, after := s.groupNames(view)
	for _, name := range shown {
		ink := theme.Secondary
		if name.index == view.Group {
			ink = theme.Text
			if view.Place.Level == OnGroups && view.Header == NoButton && !view.Place.Search {
				paint.Outlined(dst, name.area, theme.GameGroupRadius, theme.EventCardBorder, accent, blend(theme.EventCard, accent, theme.GameKeyTint))
			} else {
				paint.Outlined(dst, name.area, theme.GameGroupRadius, theme.GameGroupEdge, accent, theme.EventInk)
			}
		}
		middle := (name.area.Min.Y + name.area.Max.Y) / 2
		s.hero.Bold.Draw(dst, image.Pt(name.area.Min.X+theme.GameGroupPad, s.hero.Bold.CenteredBaseline(theme.GameGroupText, middle, "R")),
			theme.GameGroupText, ink, view.Groups[name.index].Name)
	}
	if before || after {
		hero.Chevrons(dst, theme.Right-theme.GameArrowsInset, theme.GameGroupTop+theme.GameGroupHeight/2+theme.EventChevron, accent, before, after)
	}
}

// drawGroup writes the category in the place of the selected game.
func (s *Screen) drawGroup(dst *image.RGBA, view *View) {
	group := view.Groups[view.Group]
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), view.accent(), s.fitMeta(view.meta()))
	size, _, lines := s.hero.Title(group.Name, theme.GameGroupTitles, 1)
	y := theme.EventMetaY + theme.EventTitleLead + size
	s.hero.Bold.Draw(dst, image.Pt(theme.Left, y), size, theme.Text, lines[0])
	detail, ink := group.Detail, theme.EventMuted
	if view.Notice != "" {
		detail, ink = view.Notice, theme.EventNote
	}
	s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+theme.GameGroupDetail), theme.SummarySize, ink,
		hero.Fit(s.hero.Regular, theme.SummarySize, theme.EventTextWidth, detail))
}

func (v *View) groupMeta() string {
	if len(v.Groups) < 2 {
		return v.Name
	}
	return fmt.Sprintf("%s, category %d of %d", v.Name, v.Group+1, len(v.Groups))
}

func (v *View) shelfBelow() image.Rectangle {
	return image.Rect(theme.Left, v.tilesTop(), theme.Right, theme.GameGroupEnd)
}

func (v *View) tilesTop() int {
	if len(v.Groups) < 2 {
		return theme.GameGroupAlone
	}
	return theme.GameGroupTiles
}

// drawBelow shows where Down leads. The part of area that it draws on has to be
// clean.
func (s *Screen) drawBelow(dst *image.RGBA, view *View, area image.Rectangle) {
	area = area.Intersect(view.shelfBelow())
	part := dst.SubImage(area).(*image.RGBA)
	first, end := view.window()
	for i := first; i < end; i++ {
		if view.place(i - first).Overlaps(area) {
			s.drawTile(part, view, view.place(i-first), &view.Rows[Games][i], false)
		}
	}
	if view.Loading {
		for i := range min(theme.GameGridRows*theme.GameTilesShown, view.Groups[view.Group].Total) {
			paint.Rounded(part, view.place(i), theme.GameTileRadius, theme.EventCard)
		}
	}
	fade(part)
}

// fade lets the second row of tiles sink into the background.
func fade(part *image.RGBA) {
	const height = theme.GameGroupEnd - theme.GameGroupFade
	ink := [3]int{int(theme.EventInk.R), int(theme.EventInk.G), int(theme.EventInk.B)}
	for y := max(part.Rect.Min.Y, theme.GameGroupFade); y < part.Rect.Max.Y; y++ {
		done := y - theme.GameGroupFade
		row := part.Pix[part.PixOffset(part.Rect.Min.X, y):][:4*part.Rect.Dx()]
		for i := 0; i+3 < len(row); i += 4 {
			for channel := range ink {
				value := int(row[i+channel])
				row[i+channel] = uint8(value + (ink[channel]-value)*done/height)
			}
		}
	}
}

// drawOver shows a key or an answer while the remote is above the games.
func (s *Screen) drawOver(dst *image.RGBA, before, after *View) []image.Rectangle {
	s.follow(after)
	header := before.Header != after.Header || before.Place.Search != after.Place.Search
	group := before.Group != after.Group
	level := header || before.Place.Level != after.Place.Level
	if group || before.Notice != after.Notice || before.Groups[before.Group] != after.Groups[after.Group] {
		area := heroArea(after)
		s.stage.Paint(dst, area)
		s.drawGroup(dst, after)
		s.damage = append(s.damage, area)
	}
	if group || level || before.Surprises() != after.Surprises() || len(s.damage) > 0 {
		area := s.surpriseArea()
		s.stage.Paint(dst, area)
		s.drawSurprise(dst, after)
		s.damage = append(s.damage, area)
	}
	if (group || level) && len(after.Groups) > 1 {
		s.stage.Paint(dst, namesArea())
		s.drawNames(dst, after)
		s.damage = append(s.damage, namesArea())
	}
	was, _ := before.window()
	if is, _ := after.window(); before.State != after.State || was != is {
		below := after.shelfBelow()
		s.stage.Paint(dst, below)
		s.drawBelow(dst, after, below)
		s.damage = append(s.damage, below)
	}
	if header {
		s.damage = append(s.damage, s.drawSearch(dst, after))
	}
	if group || level || before.State != after.State {
		s.damage = append(s.damage, hints.DrawOn(dst, s.hero.Regular, theme.EventInk, keys(after)))
	}
	return s.damage
}

func groupHints(view *View) []hints.Hint {
	games := hints.Hint{Key: "Down", Action: "Games"}
	if view.Place.Level == OnSurprise {
		all := []hints.Hint{{Key: "OK", Action: "Open a random game"}}
		if len(view.Groups) > 1 {
			games.Action = "Categories"
		}
		return append(all, games, hints.Hint{Key: "Up", Action: "Search"}, hints.Hint{Key: "Back", Action: "Consoles"})
	}
	var all []hints.Hint
	if len(view.Groups) > 1 {
		all = append(all, hints.Hint{Key: "Left and Right", Action: "Categories"})
	}
	if len(view.Rows[Games]) > 0 {
		all = append(all, games)
	}
	up := hints.Hint{Key: "Up", Action: "Search"}
	if view.Surprises() {
		up.Action = surprise
	}
	all = append(all, up)
	if view.Failed {
		all = append(all, hints.Hint{Key: "OK", Action: "Try again"})
	}
	return append(all, hints.Hint{Key: "Back", Action: "Consoles"})
}
