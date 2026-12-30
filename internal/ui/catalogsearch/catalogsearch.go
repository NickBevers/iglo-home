// Package catalogsearch draws the shared search screen for films, music and games.
package catalogsearch

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type View struct {
	GameScope string
	Music     bool
	Query     string
	Count     int
	Partial   bool
	Key       int
	Focus     int
	Selected  int
	Status    string
	Notice    string
	Rows      []browser.Row
	Art       map[string]image.Image
	Layout    Layout
}

type Screen struct {
	fonts *text.Fonts
	bold  *text.Fonts
}

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts: fonts, bold: bold}, nil
}

func (s *Screen) Draw(dst *image.RGBA, view View, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	section, title, instruction := "Films and series", "Search films and series", "Enter a title with the remote or keyboard."
	back := "Return or delete"
	if view.GameScope != "" {
		section, title, instruction = "Games", "Search games", fit(s.fonts, theme.MinText, theme.SearchResultsLeft-theme.Left, view.GameScope)
		back = "Return"
	} else if view.Music {
		section, title, instruction = "Iglo Music", "Search music", "Enter a song, album or artist."
	}
	topbar.DrawLocation(dst, s.fonts, section+theme.Separator+"Search")
	s.DrawTime(dst, now)
	s.bold.Draw(dst, image.Pt(theme.Left, theme.SearchTitleY), theme.BrowserLabelSize, theme.Text, title)
	s.fonts.Draw(dst, image.Pt(theme.Left, theme.SearchDescriptionY), theme.MinText, theme.Secondary, instruction)
	s.drawQuery(dst, view)
	searchkeys.Draw(dst, s.fonts, view.Key)
	s.DrawResults(dst, view)
	hints.Draw(dst, s.fonts, []hints.Hint{{Key: "OK", Action: "Choose key or open"}, {Key: "Right", Action: "Jump to results"}, {Key: "Back", Action: back}})
	return dst.Bounds()
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawCatalogTime(dst, s.fonts, s.bold, now)
}

func (s *Screen) DrawInput(dst *image.RGBA, before int, view View, queryChanged bool) []image.Rectangle {
	damage := searchkeys.DrawFocus(dst, s.fonts, before, view.Key)
	if queryChanged {
		damage = append(damage, s.drawQuery(dst, view))
	}
	return damage
}

func (s *Screen) drawQuery(dst *image.RGBA, view View) image.Rectangle {
	placeholder := "Type a title"
	if view.Music {
		placeholder = "Type a song, album or artist"
	}
	return searchkeys.DrawQuery(dst, s.fonts, view.Query, placeholder, view.Count, view.Partial)
}

func (s *Screen) DrawResults(dst *image.RGBA, view View) image.Rectangle {
	area := resultsBounds
	area.Max.Y += theme.SearchResultNotice
	paint.Fill(dst, area, theme.Background)
	clipped := dst.SubImage(resultsBounds).(*image.RGBA)
	if len(view.Rows) == 0 && view.Status != "" {
		y := resultsBounds.Min.Y + theme.BrowserLabelSize
		s.bold.Draw(clipped, image.Pt(area.Min.X, y), theme.BrowserLabelSize, theme.Text, view.Status)
		for _, line := range s.fonts.Wrap(theme.MinText, area.Dx(), view.Notice) {
			y += theme.BrowserDetailLine
			s.fonts.Draw(clipped, image.Pt(area.Min.X, y), theme.MinText, theme.Secondary, line)
		}
		return area
	}
	scroll := view.Layout.Scroll(view.Selected)
	for _, heading := range view.Layout.headings {
		y := heading.y - scroll
		if y >= resultsBounds.Min.Y && y < resultsBounds.Max.Y {
			s.bold.Draw(clipped, image.Pt(resultsBounds.Min.X, y+theme.BrowserLabelSize), theme.BrowserLabelSize, theme.Text, heading.title)
		}
	}
	s.drawCards(clipped, view, "")
	if view.Notice != "" {
		label := fit(s.fonts, theme.MinText, area.Dx(), view.Notice)
		s.fonts.Draw(dst, image.Pt(area.Min.X, area.Max.Y-theme.SearchCardGap/2), theme.MinText, theme.Secondary, label)
	}
	return area
}

func (s *Screen) DrawResultFocus(dst *image.RGBA, before View, view View) []image.Rectangle {
	if before.Layout.Scroll(before.Selected) != view.Layout.Scroll(view.Selected) {
		return []image.Rectangle{s.DrawResults(dst, view)}
	}
	if before.Focus == view.Focus {
		return nil
	}
	var damage []image.Rectangle
	for _, i := range []int{before.Focus, view.Focus} {
		if i >= 0 {
			box := view.Layout.cards[i].Sub(image.Pt(0, view.Layout.Scroll(view.Selected)))
			if box.In(resultsBounds) {
				row := view.Rows[i]
				s.drawCard(dst, box, row, view.Art[row.ArtKey], i == view.Focus, view.Layout.titles[i])
				damage = append(damage, box)
			}
		}
	}
	return damage
}

func (s *Screen) DrawArtwork(dst *image.RGBA, view View, key string) []image.Rectangle {
	return s.drawCards(dst, view, key)
}

func (s *Screen) drawCards(dst *image.RGBA, view View, key string) []image.Rectangle {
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
		s.drawCard(dst, box, view.Rows[i], view.Art[view.Rows[i].ArtKey], i == view.Focus, view.Layout.titles[i])
		damage = append(damage, box)
	}
	return damage
}

func (s *Screen) drawCard(dst *image.RGBA, box image.Rectangle, row browser.Row, cover image.Image, focused bool, titleLines []string) {
	border, fill, width := theme.DashboardBorder, theme.SelectedSurface, theme.HintCapBorder
	if focused {
		border, fill, width = theme.Focus, theme.FocusSurface, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.RowRadius, width, border, fill)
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
		paint.Rounded(dst, slot, theme.HintCapRadius, theme.Background)
		if cover != nil {
			artwork.FillClipped(dst, slot, cover)
		}
		if row.Progress > 0 {
			progress := min(1, row.Progress)
			paint.Fill(dst, image.Rect(slot.Min.X, slot.Max.Y-theme.FocusRing, slot.Min.X+int(float64(w)*progress), slot.Max.Y), theme.Focus)
		}
		labelX = slot.Max.X + theme.SearchCardGap
	}
	clip := dst.SubImage(image.Rect(labelX, content.Min.Y, content.Max.X, content.Max.Y)).(*image.RGBA)
	if len(titleLines) != 0 {
		height := gameTitleHeight(row, len(titleLines))
		y := content.Min.Y + (content.Dy()-height)/2 + theme.StatusSize
		for _, line := range titleLines {
			s.bold.Draw(clip, image.Pt(labelX, y), theme.StatusSize, theme.Text, line)
			y += theme.SearchGameTitleLine
		}
		if row.Detail != "" {
			s.fonts.Draw(clip, image.Pt(labelX, y), theme.MinText, theme.Secondary, fit(s.fonts, theme.MinText, clip.Bounds().Dx(), row.Detail))
		}
		return
	}
	at := image.Pt(labelX, s.fonts.CenteredBaseline(theme.StatusSize, (box.Min.Y+box.Max.Y)/2, row.Title))
	if row.Detail != "" {
		at.Y -= theme.MinText / 2
	}
	s.bold.Draw(clip, at, theme.StatusSize, theme.Text, fit(s.bold, theme.StatusSize, clip.Bounds().Dx(), row.Title))
	if row.Detail != "" {
		at.Y += theme.BrowserLabelSize
		s.fonts.Draw(clip, at, theme.MinText, theme.Secondary, fit(s.fonts, theme.MinText, clip.Bounds().Dx(), row.Detail))
	}
}

func fit(fonts *text.Fonts, size, width int, value string) string {
	if fonts.Width(size, value) <= width {
		return value
	}
	var prefix []rune
	for _, r := range value {
		prefix = append(prefix, r)
		if fonts.Width(size, string(prefix)+"…") > width {
			return string(prefix[:len(prefix)-1]) + "…"
		}
	}
	return string(prefix)
}
