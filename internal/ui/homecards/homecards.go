// Package homecards draws the home screen of the TV over the igloo scene.
package homecards

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

const ringReach = theme.GameRing + theme.GameRingGap

var (
	buttonsArea = image.Rect(theme.Left, theme.HomeButtonTop, theme.Right, theme.HomeButtonTop+theme.HomeButtonHeight)
	// A letter can reach a little to the left of its line.
	heroArea  = image.Rect(theme.Left-theme.GameTilePad, buttonsArea.Max.Y, theme.Left+theme.EventTextWidth, theme.HomeActionY+theme.EventActionHeight)
	shelfArea = image.Rect(theme.Left, theme.HomeTileTop, theme.Right, theme.HomeTileBottom).Inset(-ringReach)
	clockArea = image.Rect(theme.Right-theme.ClockWidth, theme.SafeY, theme.Right, theme.HeaderBaseline+theme.HeaderSpacing)
)

type buttons struct {
	now    string // the title in the player, empty without one
	paused bool
	focus  int
}

type large struct {
	meta, title, detail, action string
	ink                         color.RGBA // of the detail
}

type tile struct {
	item    Resume
	focused bool
}

// card takes the place of the tiles when there are none.
type card struct {
	title, detail, action string
	ink                   color.RGBA
	focused               bool
}

// page is all that can change, part by part.
type page struct {
	buttons buttons
	large   large
	count   int // tiles on screen
	tiles   [theme.DashboardTiles]tile
	card    card
	keys    []hints.Hint
}

type Screen struct {
	kit      hero.Type
	icons    *brandicon.Set
	stage    *gamescene.Stage
	stencil  gamescene.Stencil
	rounded  *image.RGBA // the shape of a tile
	sections []home.Section
	shown    page
	damage   []image.Rectangle
}

func New(sections []home.Section) (*Screen, error) {
	shared, err := hero.New()
	if err != nil {
		return nil, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return nil, err
	}
	rounded := image.NewRGBA(image.Rect(0, 0, theme.HomeTileWidth, theme.HomeTileHeight))
	paint.Rounded(rounded, rounded.Rect, theme.HomeTileRadius, theme.Text)
	stage := gamescene.NewStage(&gamescene.Stills{})
	shelf := shelfArea.Min.Y
	stage.Layout(shelf, []image.Rectangle{
		image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, shelf), buttonsArea, clockArea,
	})
	return &Screen{kit: shared, icons: icons, stage: stage, rounded: rounded, sections: sections}, nil
}

// Draw replaces the whole screen.
func (s *Screen) Draw(dst *image.RGBA, content Content, focus int, now time.Time, animated bool) image.Rectangle {
	s.stage.Select(gamescene.LookOf(gamescene.Igloo, gamescene.Page), now, animated)
	s.stage.Paint(dst, dst.Rect)
	s.shown = s.page(content, focus)
	s.drawBrand(dst)
	s.drawClock(dst, now)
	s.drawButtons(dst)
	s.drawLarge(dst)
	s.kit.Bold.Draw(dst, image.Pt(theme.Left, theme.HomeHeadingY), theme.BrowserLabelSize, theme.Text, "Continue watching")
	s.drawShelf(dst)
	hints.DrawOn(dst, s.kit.Regular, theme.EventInk, s.shown.keys)
	return dst.Rect
}

// Update draws the parts that differ from what is on the screen. The regions
// are valid until the next call.
func (s *Screen) Update(dst *image.RGBA, content Content, focus int) []image.Rectangle {
	before, after := s.shown, s.page(content, focus)
	s.shown, s.damage = after, s.damage[:0]
	renew := func(area image.Rectangle, paint func()) {
		s.stage.Paint(dst, area)
		paint()
		s.damage = append(s.damage, area)
	}
	if before.buttons != after.buttons {
		renew(buttonsArea, func() { s.drawButtons(dst) })
	}
	if before.large != after.large {
		renew(heroArea, func() { s.drawLarge(dst) })
	}
	if before.count != after.count || before.card != after.card {
		renew(shelfArea, func() { s.drawShelf(dst) })
	} else {
		for i := range after.count {
			if before.tiles[i] != after.tiles[i] {
				renew(cell(i), func() { s.drawTile(dst, i) })
			}
		}
	}
	if !slices.Equal(before.keys, after.keys) {
		s.damage = append(s.damage, hints.DrawOn(dst, s.kit.Regular, theme.EventInk, after.keys))
	}
	return s.damage
}

// Advance draws the next frame of the scene.
func (s *Screen) Advance(dst *image.RGBA, now time.Time) []image.Rectangle {
	regions, _ := s.stage.Tick(dst, now) // the scene never changes, so never a new page
	return regions
}

// DrawClock replaces the date and the time.
func (s *Screen) DrawClock(dst *image.RGBA, now time.Time) image.Rectangle {
	s.stage.Paint(dst, clockArea)
	s.drawClock(dst, now)
	return clockArea
}

// status is the line of a section under its name.
func (s *Screen) status(content Content, index int) (string, color.RGBA) {
	section := s.sections[index]
	switch index {
	case home.Films:
		switch content.Library {
		case Connected:
			if len(content.Resume) > 0 {
				return "Continue watching", theme.EventMuted
			}
			return "Browse library", theme.EventMuted
		case Loading:
			return "Connecting to library", theme.EventMuted
		case SignIn:
			if !content.jellyfin() {
				return "Pair with " + content.service(), theme.EventMuted
			}
			return "Sign in to Jellyfin", theme.EventMuted
		case Disconnected:
			return content.service() + " disconnected", theme.DashboardOffline
		}
	case home.Music:
		if section.Ready {
			return "Library and queue", theme.EventMuted
		}
	case home.Settings:
		return "", theme.EventMuted
	}
	return section.Status, theme.EventMuted
}

func (s *Screen) page(content Content, focus int) (p page) {
	p.buttons = buttons{now: content.Music.Title, paused: content.Music.Paused, focus: min(focus, FirstResume)}
	p.count = min(len(content.Resume), len(p.tiles))
	for i := range p.count {
		p.tiles[i] = tile{content.Resume[i], focus == FirstResume+i}
	}
	if p.count == 0 {
		p.card = content.card(focus == FirstResume)
	}
	choose := hints.Hint{Key: "Arrows", Action: "Choose"}
	switch {
	case focus >= FirstResume:
		action := p.card.action
		if i := focus - FirstResume; i < p.count {
			item := content.Resume[i]
			action = "Resume"
			p.large = large{item.Meta, item.Title, item.Left, action, theme.EventMuted}
		} else {
			detail, ink := s.status(content, home.Films)
			p.large = large{title: s.sections[home.Films].Label, detail: detail, ink: ink}
		}
		p.keys = []hints.Hint{choose, {Key: "OK", Action: action}, {Key: "Up", Action: "Apps"}}
		return p
	case focus == NowPlaying:
		p.large = large{title: content.Music.Title, detail: content.Music.Artist, action: "Open player", ink: theme.EventMuted}
	default:
		detail, ink := s.status(content, focus)
		p.large = large{title: s.sections[focus].Label, detail: detail, ink: ink}
		if s.sections[focus].Ready {
			p.large.action = "Open"
		}
	}
	p.keys = []hints.Hint{choose}
	if p.large.action != "" {
		p.keys = append(p.keys, hints.Hint{Key: "OK", Action: p.large.action})
	}
	if content.shelfCount() > 0 {
		p.keys = append(p.keys, hints.Hint{Key: "Down", Action: "Continue watching"})
	}
	return p
}

func (c Content) card(focused bool) card {
	empty := card{"Nothing to continue yet", "Start a film or episode to pick it up here.", "Browse films", theme.Text, focused}
	switch c.Library {
	case Loading:
		return card{title: "Loading your library", ink: theme.Text}
	case NotConfigured:
		return card{title: "Video library setup needed", detail: "Connect Iglo Video or Jellyfin to see your titles here.", ink: theme.Text}
	case SignIn:
		if !c.jellyfin() {
			return card{"Pair with " + c.service(), "Open Films and series to see the code.", "Pair", theme.Text, focused}
		}
		return card{"Sign in to Jellyfin", "Approve the TV on a signed-in device.", "Sign in", theme.Text, focused}
	case Disconnected:
		return card{"Library disconnected", "Check that the " + c.service() + " server is reachable.", "Retry connection", theme.DashboardOffline, focused}
	}
	return empty
}

func (s *Screen) drawBrand(dst *image.RGBA) {
	top := theme.HeaderBaseline - (theme.HomeIconSize+theme.RailLabelSize*2/3)/2
	s.icons.Draw(dst, image.Rect(theme.Left, top, theme.Left+theme.HomeIconSize, top+theme.HomeIconSize), brandicon.Home)
	s.kit.Bold.Draw(dst, image.Pt(theme.Left+theme.HomeIconSize+theme.HomeIconGap, theme.HeaderBaseline), theme.RailLabelSize, theme.Text, "Iglo Home")
}

func (s *Screen) drawClock(dst *image.RGBA, now time.Time) {
	fonts := s.kit.Regular
	clock, date := now.Format(theme.ClockFormat), now.Format(theme.DateFormat)
	x := theme.Right - fonts.Width(theme.ClockSize, clock)
	fonts.Draw(dst, image.Pt(x, theme.HeaderBaseline), theme.ClockSize, theme.Text, clock)
	x -= theme.DateGap + fonts.Width(theme.DateSize, date)
	fonts.Draw(dst, image.Pt(x, theme.HeaderBaseline), theme.DateSize, theme.Secondary, date)
}

func (s *Screen) drawButtons(dst *image.RGBA) {
	shown, x := s.shown.buttons, theme.Left
	bold, regular := s.kit.Bold, s.kit.Regular
	button := func(index int, label, more string) {
		width := bold.Width(theme.MinText, label) + 2*theme.HomeButtonPad
		if more != "" {
			room := min(theme.HomeNowWidth, theme.Right-x) - width - theme.HomeNowGap
			more = hero.Fit(regular, theme.MinText, room, more)
			width += theme.HomeNowGap + regular.Width(theme.MinText, more)
		}
		area := image.Rect(x, buttonsArea.Min.Y, x+width, buttonsArea.Max.Y)
		ink, second := theme.Text, theme.EventMuted
		if shown.focus == index {
			ink, second = theme.EventInk, theme.EventInk
			paint.Rounded(dst, area, theme.HomeButtonRadius, theme.Focus)
		} else {
			paint.Outlined(dst, area, theme.HomeButtonRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
		}
		baseline := bold.CenteredBaseline(theme.MinText, (area.Min.Y+area.Max.Y)/2, "R")
		bold.Draw(dst, image.Pt(x+theme.HomeButtonPad, baseline), theme.MinText, ink, label)
		if more != "" {
			at := image.Pt(x+theme.HomeButtonPad+bold.Width(theme.MinText, label)+theme.HomeNowGap, baseline)
			regular.Draw(dst, at, theme.MinText, second, more)
		}
		x = area.Max.X + theme.HomeButtonGap
	}
	for index := home.Films; index < home.SectionCount; index++ {
		button(index, s.sections[index].Label, "")
	}
	if shown.now != "" {
		state := "Now playing"
		if shown.paused {
			state = "Paused"
		}
		button(NowPlaying, state, shown.now)
	}
}

func (s *Screen) drawLarge(dst *image.RGBA) {
	shown := s.shown.large
	accent := color.RGBA(theme.GameIgloo.Inks[theme.GameAccent])
	if shown.meta != "" {
		s.kit.Meta(dst, image.Pt(theme.Left, theme.HomeMetaY), accent, shown.meta)
	}
	size, lead, lines := s.kit.Title(shown.title, theme.HomeTitles, 2)
	for i, line := range lines {
		s.kit.Bold.Draw(dst, image.Pt(theme.Left, theme.HomeTitleY-(len(lines)-1-i)*lead), size, theme.Text, line)
	}
	if shown.detail != "" {
		s.kit.Regular.Draw(dst, image.Pt(theme.Left, theme.HomeDetailY), theme.SummarySize, shown.ink,
			hero.Fit(s.kit.Regular, theme.SummarySize, theme.EventTextWidth, shown.detail))
	}
	if shown.action == "" {
		return
	}
	_, middle, ink := s.kit.Button(dst, image.Pt(theme.Left, theme.HomeActionY), accent, true, shown.action)
	s.stencil.Draw(dst, dst.Rect, gamescene.ArrowIcon, middle, theme.EventActionIcon, 0, ink, ink)
}

func place(i int) image.Rectangle {
	x := theme.Left + i*(theme.HomeTileWidth+theme.HomeTileGap)
	return image.Rect(x, theme.HomeTileTop, x+theme.HomeTileWidth, theme.HomeTileTop+theme.HomeTileHeight)
}

// cell is a tile with its ring and its two lines.
func cell(i int) image.Rectangle {
	area := place(i)
	area.Max.Y = theme.HomeTileBottom
	return area.Inset(-ringReach)
}

func (s *Screen) drawShelf(dst *image.RGBA) {
	for i := range s.shown.count {
		s.drawTile(dst, i)
	}
	if s.shown.count > 0 {
		return
	}
	shown := s.shown.card
	bold, regular := s.kit.Bold, s.kit.Regular
	area := image.Rect(theme.Left, theme.HomeTileTop, theme.Right, theme.HomeTileTop+theme.HomeTileHeight)
	paint.Outlined(dst, area, theme.HomeTileRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
	left, width := area.Min.X+theme.HomeCardInset, area.Dx()-3*theme.HomeCardInset-theme.HomeActionWidth
	bold.Draw(dst, image.Pt(left, area.Min.Y+theme.HomeCardTitle), theme.MusicMetaSize, shown.ink,
		hero.Fit(bold, theme.MusicMetaSize, width, shown.title))
	if shown.detail != "" {
		regular.Draw(dst, image.Pt(left, area.Min.Y+theme.HomeCardDetail), theme.MinText, theme.EventMuted,
			hero.Fit(regular, theme.MinText, width, shown.detail))
	}
	if shown.action == "" {
		return
	}
	top := (area.Min.Y + area.Max.Y - theme.HomeActionHeight) / 2
	button := image.Rect(area.Max.X-theme.HomeCardInset-theme.HomeActionWidth, top, area.Max.X-theme.HomeCardInset, top+theme.HomeActionHeight)
	ink := theme.Text
	if shown.focused {
		ink = theme.EventInk
		paint.Rounded(dst, button, theme.HomeTileRadius, theme.Focus)
	} else {
		paint.Outlined(dst, button, theme.HomeTileRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
	}
	x := button.Min.X + (button.Dx()-bold.Width(theme.MinText, shown.action))/2
	bold.Draw(dst, image.Pt(x, bold.CenteredBaseline(theme.MinText, (button.Min.Y+button.Max.Y)/2, "R")), theme.MinText, ink, shown.action)
}

func (s *Screen) drawTile(dst *image.RGBA, i int) {
	shown, area := s.shown.tiles[i], place(i)
	bold, regular := s.kit.Bold, s.kit.Regular
	if shown.focused {
		paint.Outlined(dst, area.Inset(-ringReach), theme.HomeTileRadius+ringReach, theme.GameRing, theme.Focus, theme.EventInk)
	}
	item := shown.item
	if item.Artwork != nil {
		paint.Rounded(dst, area, theme.HomeTileRadius, theme.EventCard)
		draw.DrawMask(dst, area, item.Artwork, item.Artwork.Bounds().Min, s.rounded, image.Point{}, draw.Over)
	} else {
		paint.Outlined(dst, area, theme.HomeTileRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
		lines := hero.Wrap(bold, theme.MinText, area.Dx()-2*theme.GameTilePad, 3, item.Title)
		y := (area.Min.Y+area.Max.Y)/2 - (len(lines)-1)*theme.HomeHolderLine/2 + theme.MinText/3
		for _, line := range lines {
			x := area.Min.X + (area.Dx()-bold.Width(theme.MinText, line))/2
			bold.Draw(dst, image.Pt(x, y), theme.MinText, theme.EventMuted, line)
			y += theme.HomeHolderLine
		}
	}
	if item.Progress > 0 {
		track := image.Rect(area.Min.X+theme.HomeBarInset, area.Max.Y-theme.HomeBarBottom-theme.HomeBarHeight,
			area.Max.X-theme.HomeBarInset, area.Max.Y-theme.HomeBarBottom)
		paint.Rounded(dst, track, track.Dy()/2, theme.DashboardTrack)
		track.Max.X = track.Min.X + int(float64(track.Dx())*min(1, item.Progress))
		paint.Rounded(dst, track, track.Dy()/2, theme.Focus)
	}
	ink := theme.EventMuted
	if shown.focused {
		ink = theme.Text
	}
	bold.Draw(dst, image.Pt(area.Min.X, area.Max.Y+theme.HomeTileName), theme.MinText, ink,
		hero.Fit(bold, theme.MinText, area.Dx(), item.Title))
	regular.Draw(dst, image.Pt(area.Min.X, area.Max.Y+theme.HomeTileDetail), theme.MinText, theme.EventMuted,
		hero.Fit(regular, theme.MinText, area.Dx(), item.Detail))
}
