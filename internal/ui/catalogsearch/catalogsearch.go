// Package catalogsearch draws the shared search screen for films and music.
package catalogsearch

import (
	"image"
	"slices"
	"strconv"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/backdrop"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

type View struct {
	Music    bool
	Query    string
	Count    int
	Partial  bool
	Key      int
	Focus    int
	Selected int
	Status   string
	Notice   string
	Rows     []browser.Row
	Art      map[string]image.Image
	Layout   Layout
}

// Screen draws the search over the igloo scene, with the field and keys of Games.
type Screen struct {
	backdrop.Page
	meta string
	keys []hints.Hint
	said string // the words in the place of the matches, as on screen
}

// New takes the stills from outside, so that the pages share them.
func New(stills *gamescene.Stills) (*Screen, error) {
	page, err := backdrop.New(stills)
	if err != nil {
		return nil, err
	}
	return &Screen{Page: page}, nil
}

func (s *Screen) Draw(dst *image.RGBA, view View) image.Rectangle {
	keys := searchkeys.KeyArea(searchkeys.Submit)
	section := "Films and series"
	if view.Music {
		section = "Iglo Music"
	}
	s.Open(dst, []image.Rectangle{image.Rect(0, 0, theme.Left+theme.SearchWidth, keys.Max.Y), paneArea()}, section, "Search")
	s.meta, s.keys = meta(view), keyHints(view)
	s.drawMeta(dst)
	s.drawField(dst, view)
	for i := range searchkeys.Count {
		searchkeys.DrawKey(dst, s.Hero, i, i == view.Key, backdrop.Accent())
	}
	s.drawPane(dst, view)
	hints.DrawOn(dst, s.Hero.Regular, theme.EventInk, s.keys)
	return dst.Bounds()
}

// meta is the accent line: the match that has the keys, or else what is searched.
func meta(view View) string {
	if view.Focus >= 0 && view.Focus < len(view.Rows) && view.Rows[view.Focus].Meta != "" {
		return view.Rows[view.Focus].Meta
	}
	if view.Music {
		return "Search music"
	}
	return "Search films and series"
}

func metaArea() image.Rectangle {
	return image.Rect(theme.Left, theme.HeaderBaseline+theme.HeaderSpacing, theme.Left+theme.SearchWidth, theme.GameFieldTop)
}

func (s *Screen) drawMeta(dst *image.RGBA) {
	label := s.Hero.FitMeta(s.meta, theme.SearchWidth)
	s.Hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), backdrop.Accent(), label)
}

func keyHints(view View) []hints.Hint {
	if view.Focus >= 0 {
		open := "Open"
		if view.Focus < len(view.Rows) && view.Rows[view.Focus].Title == "More" {
			open = "Load more"
		}
		return []hints.Hint{{Key: "Arrows", Action: "Choose"}, {Key: "OK", Action: open}, {Key: "Back", Action: "Keyboard"}}
	}
	all := []hints.Hint{{Key: "OK", Action: "Choose key"}}
	if len(view.Rows) > 0 {
		all = append(all, hints.Hint{Key: "Right", Action: "Jump to results"})
	}
	back := "Return"
	if view.Query != "" {
		back = "Delete"
	}
	return append(all, hints.Hint{Key: "Back", Action: back})
}

// renew draws again what depends on the focus and the words around the keys.
func (s *Screen) renew(dst *image.RGBA, view View) (damage []image.Rectangle) {
	if next := meta(view); next != s.meta {
		s.meta = next
		s.Clear(dst, metaArea())
		s.drawMeta(dst)
		damage = append(damage, metaArea())
	}
	if next := keyHints(view); !slices.Equal(next, s.keys) {
		s.keys = next
		damage = append(damage, hints.DrawOn(dst, s.Hero.Regular, theme.EventInk, next))
	}
	return damage
}

func (s *Screen) DrawInput(dst *image.RGBA, before int, view View, queryChanged bool) []image.Rectangle {
	damage := s.renew(dst, view)
	if before != view.Key {
		for _, key := range [...]int{before, view.Key} {
			if key >= 0 {
				s.Clear(dst, searchkeys.KeyArea(key))
				damage = append(damage, searchkeys.DrawKey(dst, s.Hero, key, key == view.Key, backdrop.Accent()))
			}
		}
	}
	if queryChanged {
		s.Clear(dst, searchkeys.FieldArea())
		s.drawField(dst, view)
		damage = append(damage, searchkeys.FieldArea())
	}
	return damage
}

func (s *Screen) drawField(dst *image.RGBA, view View) {
	placeholder := "Type a title"
	if view.Music {
		placeholder = "Type a song, album or artist"
	}
	found := ""
	switch {
	case view.Count < 0:
	case view.Partial:
		found = strconv.Itoa(view.Count) + "+ matches"
	case view.Count == 1:
		found = "1 match"
	default:
		found = strconv.Itoa(view.Count) + " matches"
	}
	searchkeys.DrawField(dst, s.Hero, view.Query, placeholder, found, backdrop.Accent())
}

// paneArea is the room of the matches and the notice below them.
func paneArea() image.Rectangle {
	area := resultsBounds
	area.Max.Y += theme.SearchResultNotice
	return area
}

func (s *Screen) DrawResults(dst *image.RGBA, view View) []image.Rectangle {
	damage := s.renew(dst, view)
	// Each letter asks for this, mostly while the same words still stand.
	if said := words(view); said != "" && said == s.said {
		return damage
	}
	s.Clear(dst, paneArea())
	s.drawPane(dst, view)
	return append(damage, paneArea())
}

// words are what stands in the place of the matches, or empty when there are some.
func words(view View) string {
	if len(view.Rows) > 0 || view.Status == "" {
		return ""
	}
	return view.Status + "\n" + view.Notice
}

func (s *Screen) drawPane(dst *image.RGBA, view View) {
	s.said = words(view)
	area := paneArea()
	clipped := dst.SubImage(resultsBounds).(*image.RGBA)
	if len(view.Rows) == 0 && view.Status != "" {
		y := area.Min.Y + theme.BrowserLabelSize
		s.Hero.Bold.Draw(clipped, image.Pt(area.Min.X, y), theme.BrowserLabelSize, theme.Text, hero.Fit(s.Hero.Bold, theme.BrowserLabelSize, area.Dx(), view.Status))
		for _, line := range s.Hero.Regular.Wrap(theme.MinText, area.Dx(), view.Notice) {
			y += theme.BrowserDetailLine
			s.Hero.Regular.Draw(clipped, image.Pt(area.Min.X, y), theme.MinText, theme.EventMuted, line)
		}
		return
	}
	scroll := view.Layout.Scroll(view.Selected)
	for _, heading := range view.Layout.headings {
		y := heading.y - scroll
		if y >= resultsBounds.Min.Y && y < resultsBounds.Max.Y {
			s.Hero.Heading(clipped, image.Pt(area.Min.X, y+theme.BrowserLabelSize), heading.title)
		}
	}
	s.drawCards(clipped, view, "", false)
	if view.Notice != "" {
		label := hero.Fit(s.Hero.Regular, theme.MinText, area.Dx(), view.Notice)
		s.Hero.Regular.Draw(dst, image.Pt(area.Min.X, area.Max.Y-theme.SearchCardGap/2), theme.MinText, theme.EventMuted, label)
	}
}

func (s *Screen) DrawResultFocus(dst *image.RGBA, before View, view View) []image.Rectangle {
	if before.Layout.Scroll(before.Selected) != view.Layout.Scroll(view.Selected) {
		return s.DrawResults(dst, view)
	}
	damage := s.renew(dst, view)
	if before.Focus == view.Focus {
		return damage
	}
	for _, i := range []int{before.Focus, view.Focus} {
		if i >= 0 {
			box := view.Layout.cards[i].Sub(image.Pt(0, view.Layout.Scroll(view.Selected)))
			if box.In(resultsBounds) {
				s.Clear(dst, box)
				s.drawCard(dst, box, view.Rows[i], view.Art[view.Rows[i].ArtKey], i == view.Focus)
				damage = append(damage, box)
			}
		}
	}
	return damage
}

func (s *Screen) DrawArtwork(dst *image.RGBA, view View, key string) []image.Rectangle {
	return s.drawCards(dst, view, key, true)
}

func (s *Screen) drawCards(dst *image.RGBA, view View, key string, clear bool) []image.Rectangle {
	scroll := view.Layout.Scroll(view.Selected)
	var damage []image.Rectangle
	for i, card := range view.Layout.cards {
		if key != "" && view.Rows[i].ArtKey != key {
			continue
		}
		box := card.Sub(image.Pt(0, scroll))
		if !box.In(resultsBounds) {
			continue
		}
		if clear {
			s.Clear(dst, box)
		}
		s.drawCard(dst, box, view.Rows[i], view.Art[view.Rows[i].ArtKey], i == view.Focus)
		damage = append(damage, box)
	}
	return damage
}

func (s *Screen) drawCard(dst *image.RGBA, box image.Rectangle, row browser.Row, cover image.Image, focused bool) {
	border, edge, fill := 1, theme.EventCardEdge, theme.EventCard
	if focused {
		border, edge, fill = theme.EventCardBorder, backdrop.Accent(), paint.Blend(theme.EventCard, backdrop.Accent(), theme.GameCardTint)
	}
	paint.Outlined(dst, box, theme.EventCardRadius, border, edge, fill)
	content := box.Inset(theme.FilmTileInset)
	labelX := content.Min.X
	if row.Kind != "" || row.ArtKey != "" {
		w, h := theme.SearchSquareArt, theme.SearchSquareArt
		if row.Wide || row.Kind == "Episode" {
			w, h = theme.SearchEpisodeWidth, theme.SearchSquareArt
		} else if row.Kind == "Film" || row.Kind == "Series" || row.Kind == "Season" {
			w, h = theme.SearchPosterWidth, theme.SearchPosterHeight
		}
		y := (content.Min.Y + content.Max.Y - h) / 2
		slot := image.Rect(content.Min.X, y, content.Min.X+w, y+h)
		paint.Rounded(dst, slot, theme.HintCapRadius, theme.GameTileBack)
		if cover != nil {
			artwork.FillClipped(dst, slot, cover)
		}
		if row.Progress > 0 {
			bar := slot.Inset(2 * theme.FilmBarBack)
			bar.Min.Y = bar.Max.Y - theme.FilmProgressHeight
			hero.Progress(dst, bar, row.Progress)
		}
		labelX = slot.Max.X + theme.SearchCardGap
	}
	clip := dst.SubImage(image.Rect(labelX, content.Min.Y, content.Max.X, content.Max.Y)).(*image.RGBA)
	at := image.Pt(labelX, s.Hero.Regular.CenteredBaseline(theme.StatusSize, (box.Min.Y+box.Max.Y)/2, "R"))
	if row.Detail != "" {
		at.Y -= theme.MinText / 2
	}
	s.Hero.Bold.Draw(clip, at, theme.StatusSize, theme.Text, hero.Fit(s.Hero.Bold, theme.StatusSize, clip.Bounds().Dx(), row.Title))
	if row.Detail != "" {
		at.Y += theme.BrowserLabelSize
		s.Hero.Regular.Draw(clip, at, theme.MinText, theme.EventMuted, hero.Fit(s.Hero.Regular, theme.MinText, clip.Bounds().Dx(), row.Detail))
	}
}
