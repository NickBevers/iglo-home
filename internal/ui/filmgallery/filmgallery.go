// Package filmgallery draws the Films and series landing page and poster grid.
package filmgallery

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type Screen struct{ fonts *text.Fonts }

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts}, nil
}

func (s *Screen) Draw(dst *image.RGBA, page browser.Page, layout Layout, focus int, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	topbar.DrawTime(dst, s.fonts, now)
	s.DrawContents(dst, page, layout, focus)
	return dst.Bounds()
}

// DrawContents updates a category without touching the top right clock.
func (s *Screen) DrawContents(dst *image.RGBA, page browser.Page, layout Layout, focus int) []image.Rectangle {
	header := image.Rect(theme.Left, theme.SafeY, theme.Right-theme.ClockWidth, theme.FilmNavTop)
	paint.Fill(dst, header, theme.Background)
	s.drawHeading(dst.SubImage(header).(*image.RGBA), page)
	return []image.Rectangle{header, s.drawNav(dst, page, layout, focus), s.drawShelf(dst, page, layout, focus)}
}

func (s *Screen) DrawFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	var damage []image.Rectangle
	if previous < layout.Navigation || focus < layout.Navigation {
		damage = append(damage, s.drawNav(dst, page, layout, focus))
	}
	before, _ := layout.Visible(len(page.Rows), previous)
	first, end := layout.Visible(len(page.Rows), focus)
	if before != first {
		return append(damage, s.drawShelf(dst, page, layout, focus))
	}
	for _, i := range []int{previous, focus} {
		if i >= first && i < end {
			damage = append(damage, s.drawCard(dst, page, layout, i, first, i == focus))
		}
	}
	return damage
}

func (s *Screen) DrawArtwork(dst *image.RGBA, page browser.Page, layout Layout, focus int, key string) []image.Rectangle {
	var damage []image.Rectangle
	first, end := layout.Visible(len(page.Rows), focus)
	for i := first; i < end; i++ {
		if page.Rows[i].ArtKey == key {
			damage = append(damage, s.drawCard(dst, page, layout, i, first, i == focus))
		}
	}
	return damage
}

func (s *Screen) drawHeading(dst *image.RGBA, page browser.Page) {
	if page.Title == page.Section {
		topbar.DrawLocation(dst, s.fonts, page.Section)
		return
	}
	at := image.Pt(theme.Left, theme.HeaderBaseline)
	parent := page.Section + theme.Separator
	s.fonts.Draw(dst, at, theme.HeaderSize, theme.Secondary, parent)
	at.X += s.fonts.Width(theme.HeaderSize, parent)
	s.line(dst, image.Rect(at.X, theme.SafeY, theme.Right-theme.ClockWidth, theme.FilmNavTop), at.Y, theme.HeaderSize, page.Title, false)
}

func (s *Screen) drawNav(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := image.Rect(theme.Left, theme.FilmNavTop, theme.Right, theme.FilmNavTop+theme.FilmNavHeight)
	if layout.Navigation == 0 {
		return image.Rectangle{}
	}
	paint.Fill(dst, area, theme.Background)
	search := layout.SearchIndex()
	tabs, width := layout.Navigation, area.Dx()
	if search >= 0 {
		tabs, width = search, width-theme.FilmNavSearchWidth-theme.FilmNavGap
	}
	first := layout.NavFirst
	slot := width / theme.FilmNavColumns
	x := area.Min.X
	for i := first; i < min(tabs, first+theme.FilmNavColumns); i++ {
		width := slot
		if search >= 0 && i == 0 {
			width += theme.FilmNavLongExtra
		} else if search >= 0 && first == 0 {
			width -= theme.FilmNavLongExtra / (theme.FilmNavColumns - 1)
		}
		box := image.Rect(x, area.Min.Y, x+width-theme.FilmNavGap, area.Max.Y)
		s.navButton(dst, box, page.Rows[i].Title, i == focus, i == layout.Active)
		x += width
	}
	if search >= 0 {
		box := image.Rect(area.Max.X-theme.FilmNavSearchWidth, area.Min.Y, area.Max.X, area.Max.Y)
		s.navButton(dst, box, page.Rows[search].Title, search == focus, false)
	}
	return area
}

func (s *Screen) navButton(dst *image.RGBA, box image.Rectangle, label string, focused, selected bool) {
	surface(dst, box, focused)
	ink := theme.Text
	if selected {
		border, width := theme.Text, theme.HintCapBorder
		if focused {
			border, width = theme.Focus, theme.FocusRing
		}
		paint.Outlined(dst, box, theme.RowRadius, width, border, theme.Text)
		ink = theme.Background
	}
	inner := box.Inset(theme.FilmTileInset)
	if width := s.fonts.Width(theme.MinText, label); width < inner.Dx() {
		inner.Min.X += (inner.Dx() - width) / 2
	}
	s.lineInk(dst, inner, box.Min.Y+box.Dy()/2+theme.MinText/3, theme.MinText, label, ink)
}

func (s *Screen) drawShelf(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := image.Rect(theme.Left, theme.FilmNavTop+theme.FilmNavHeight, theme.Right, theme.FilmGridBottom)
	paint.Fill(dst, area, theme.Background)
	if layout.Landing != nil {
		s.drawLanding(dst, page, layout, focus)
		return area
	}
	first, end := layout.Visible(len(page.Rows), focus)
	if first == end {
		s.empty(dst, image.Rect(area.Min.X, theme.FilmGridTop, area.Max.X, theme.FilmGridTop+theme.FilmEmptyHeight), page.Notice)
	} else if layout.Total > 0 {
		count := fmt.Sprintf("%d–%d of %d titles", layout.Offset+first-layout.Navigation+1,
			min(layout.Total, layout.Offset+end-layout.Navigation), layout.Total)
		x := area.Max.X - s.fonts.Width(theme.MinText, count)
		s.fonts.Draw(dst, image.Pt(x, area.Min.Y+theme.MinText), theme.MinText, theme.Secondary, count)
	}
	for i := first; i < end; i++ {
		s.drawCard(dst, page, layout, i, first, i == focus)
	}
	return area
}

func (s *Screen) empty(dst *image.RGBA, area image.Rectangle, label string) {
	surface(dst, area, false)
	if label == "" {
		label = "Nothing to show here yet."
	}
	s.line(dst, area.Inset(theme.FilmGap), area.Min.Y+area.Dy()/2+theme.MinText/3, theme.MinText, label, true)
}

func (s *Screen) line(dst *image.RGBA, area image.Rectangle, baseline, size int, label string, secondary bool) {
	ink := theme.Text
	if secondary {
		ink = theme.Secondary
	}
	s.lineInk(dst, area, baseline, size, label, ink)
}

func (s *Screen) lineInk(dst *image.RGBA, area image.Rectangle, baseline, size int, label string, ink color.RGBA) {
	if area.Empty() {
		return
	}
	if s.fonts.Width(size, label) > area.Dx() {
		characters := []rune(label)
		for len(characters) > 0 && s.fonts.Width(size, string(characters)+"…") > area.Dx() {
			characters = characters[:len(characters)-1]
		}
		label = string(characters) + "…"
	}
	s.fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(area.Min.X, baseline), size, ink, label)
}

func surface(dst *image.RGBA, box image.Rectangle, focused bool) {
	paint.Fill(dst, box, theme.Background)
	if focused {
		paint.Outlined(dst, box, theme.RowRadius, theme.FocusRing, theme.Focus, theme.FocusSurface)
	} else {
		paint.Outlined(dst, box, theme.RowRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)
	}
}
