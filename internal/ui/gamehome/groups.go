package gamehome

import (
	"fmt"
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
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
	first, end := hero.Window(len(view.Groups), view.Group, width, theme.GameGroupRight-theme.Left, theme.GameGroupGap)
	x := theme.Left
	for i := first; i < end; i++ {
		shown = append(shown, groupName{i, image.Rect(x, theme.GameGroupTop, x+width(i), theme.GameGroupTop+theme.GameGroupHeight)})
		x += width(i) + theme.GameGroupGap
	}
	return shown, first > 0, end < len(view.Groups)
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
		selected := name.index == view.Group
		focused := selected && view.Place.Level == OnGroups && view.Header == NoButton && !view.Place.Search
		s.hero.Pill(dst, name.area, accent, selected, focused, view.Groups[name.index].Name)
	}
	if before || after {
		hero.Chevrons(dst, theme.Right-theme.GameArrowsInset, theme.GameGroupTop+theme.GameGroupHeight/2+theme.EventChevron, accent, before, after)
	}
}

// drawGroup writes the category in the place of the selected game.
func (s *Screen) drawGroup(dst *image.RGBA, view *View) {
	group := view.Groups[view.Group]
	s.hero.Meta(dst, image.Pt(theme.Left, theme.ListMetaY), view.accent(), s.fitMeta(view.meta()))
	large, _, lines := s.hero.Title(group.Name, theme.GameGroupTitles, 1)
	y := theme.ListMetaY + theme.EventTitleLead + large
	s.hero.Bold.Draw(dst, image.Pt(theme.Left, y), large, theme.Text, lines[0])
	detail, ink := group.Detail, theme.EventMuted
	if view.Notice != "" {
		detail, ink = view.Notice, theme.EventNote
	}
	at, size := image.Pt(theme.Left, y+theme.GameGroupDetail), theme.SummarySize
	if view.Surprises() {
		// The line stands beside the button, which is between it and the names.
		button := s.surpriseArea()
		at.X = button.Max.X + theme.GameQuietGap
		if s.hero.Regular.Width(size, detail) > theme.Left+theme.EventTextWidth-at.X {
			size = theme.MinText // a message of the service can be long
		}
		at.Y = s.hero.Regular.CenteredBaseline(size, (button.Min.Y+button.Max.Y)/2, "R")
	}
	s.hero.Regular.Draw(dst, at, size, ink,
		hero.Fit(s.hero.Regular, size, theme.Left+theme.EventTextWidth-at.X, detail))
}

func (v *View) groupMeta() string {
	if len(v.Groups) < 2 {
		return v.Name
	}
	return fmt.Sprintf("%s, category %d of %d", v.Name, v.Group+1, len(v.Groups))
}

func (v *View) shelfBelow() image.Rectangle {
	return image.Rect(theme.Left, theme.GameGridTop, theme.Right, theme.Bottom)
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
}

// drawOver shows a key or an answer while the remote is above the games.
func (s *Screen) drawOver(dst *image.RGBA, before, after *View) []image.Rectangle {
	s.follow(after)
	header := before.Header != after.Header || before.Place.Search != after.Place.Search
	group := before.Group != after.Group
	level := header || before.Place.Level != after.Place.Level
	// The button lies in the area of the category, which paints it again.
	if group || before.Notice != after.Notice || before.Surprises() != after.Surprises() || before.Groups[before.Group] != after.Groups[after.Group] {
		area := heroArea(after)
		s.stage.Paint(dst, area)
		s.drawGroup(dst, after)
		s.drawSurprise(dst, after)
		s.damage = append(s.damage, area)
	} else if level {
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
	return s.damage
}
