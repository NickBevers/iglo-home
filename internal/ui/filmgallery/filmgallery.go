// Package filmgallery draws the artwork shelves in Films and series.
package filmgallery

import (
	"fmt"
	"image"
	"image/draw"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type Layout struct {
	Navigation int
	Shelf      string
}

func (l Layout) Visible(count, focus int) (start, end int) {
	index := max(0, focus-l.Navigation)
	start = l.Navigation + index/theme.FilmColumns*theme.FilmColumns
	return start, min(start+theme.FilmColumns, count)
}

func (l Layout) Move(count, focus int, key input.Kind) int {
	if count == 0 {
		return 0
	}
	inNav := focus < l.Navigation
	low, high := l.Navigation, count-1
	if inNav {
		low, high = 0, l.Navigation-1
	}
	switch key {
	case input.Left:
		return max(low, focus-1)
	case input.Right:
		return min(high, focus+1)
	case input.Up:
		if !inNav {
			if l.Navigation > 0 {
				return min(l.Navigation-1, (focus-l.Navigation)%theme.FilmColumns)
			}
			return max(0, focus-theme.FilmColumns)
		}
	case input.Down:
		if inNav && count > l.Navigation {
			return min(count-1, l.Navigation+focus%theme.FilmColumns)
		}
		if !inNav {
			_, end := l.Visible(count, focus)
			if end < count {
				return min(count-1, focus+theme.FilmColumns)
			}
		}
	}
	return focus
}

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
	topbar.DrawLocation(dst, s.fonts, page.Section)
	topbar.DrawTime(dst, s.fonts, now)
	s.drawNav(dst, page, layout, focus)
	s.drawShelf(dst, page, layout, focus)
	s.drawSummary(dst, page, layout, focus)
	hints.Draw(dst, s.fonts, []hints.Hint{{Key: "Arrows", Action: "Browse"}, {Key: "OK", Action: "Open"}, {Key: "Back", Action: "Return"}})
	return dst.Bounds()
}

func (s *Screen) DrawFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	damage := []image.Rectangle{s.drawSummary(dst, page, layout, focus)}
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
			damage = append(damage, s.drawCard(dst, page, i, i-first, i == focus))
		}
	}
	return damage
}

func (s *Screen) DrawArtwork(dst *image.RGBA, page browser.Page, layout Layout, focus int, key string) []image.Rectangle {
	var damage []image.Rectangle
	first, end := layout.Visible(len(page.Rows), focus)
	for i := first; i < end; i++ {
		if page.Rows[i].ArtKey == key {
			damage = append(damage, s.drawCard(dst, page, i, i-first, i == focus))
		}
	}
	return damage
}

func (s *Screen) drawNav(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := image.Rect(theme.Left, theme.FilmNavTop, theme.Right, theme.FilmNavTop+theme.FilmNavHeight)
	paint.Fill(dst, area, theme.Background)
	first := 0
	if focus < layout.Navigation {
		first = focus / theme.FilmColumns * theme.FilmColumns
	}
	for i := first; i < min(layout.Navigation, first+theme.FilmColumns); i++ {
		box := tile(i-first, area.Min.Y, area.Max.Y)
		surface(dst, box, i == focus)
		s.line(dst, box.Inset(theme.FilmTileInset), box.Min.Y+45, theme.MinText, page.Rows[i].Title, false)
	}
	return area
}

func (s *Screen) drawShelf(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := image.Rect(theme.Left, theme.FilmShelfY-theme.TitleSize, theme.Right, theme.FilmTileBottom)
	paint.Fill(dst, area, theme.Background)
	first, end := layout.Visible(len(page.Rows), focus)
	title := area
	if count := len(page.Rows) - layout.Navigation; count > theme.FilmColumns {
		label := fmt.Sprintf("Page %d of %d", (first-layout.Navigation)/theme.FilmColumns+1, (count+theme.FilmColumns-1)/theme.FilmColumns)
		x := theme.Right - s.fonts.Width(theme.MinText, label)
		s.line(dst, image.Rect(x, area.Min.Y, area.Max.X, area.Max.Y), theme.FilmShelfY, theme.MinText, label, true)
		title.Max.X = x - theme.FilmGap
	}
	s.line(dst, title, theme.FilmShelfY, theme.TitleSize, layout.Shelf, false)
	for i := first; i < end; i++ {
		s.drawCard(dst, page, i, i-first, i == focus)
	}
	return area
}

func (s *Screen) drawCard(dst *image.RGBA, page browser.Page, index, col int, focused bool) image.Rectangle {
	box := tile(col, theme.FilmTileTop, theme.FilmTileBottom)
	row := page.Rows[index]
	surface(dst, box, focused)
	inner := box.Inset(theme.FilmTileInset)
	art := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+theme.FilmArtHeight)
	paint.Rounded(dst, art, theme.FilmTileInset, theme.Background)
	if cover := page.Thumbnails[row.ArtKey]; cover != nil {
		at := art.Min.Add(art.Size().Sub(cover.Bounds().Size()).Div(2))
		draw.Draw(dst, image.Rectangle{Min: at, Max: at.Add(cover.Bounds().Size())}.Intersect(art), cover, cover.Bounds().Min, draw.Over)
	}
	s.line(dst, inner, theme.FilmTitleY, theme.FilmLabelSize, row.Title, false)
	s.line(dst, inner, theme.FilmDetailY, theme.MinText, row.Detail, true)
	return box
}

func (s *Screen) drawSummary(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := image.Rect(theme.Left, theme.FilmSummaryTop-theme.FilmLabelSize, theme.Right, theme.HintTop)
	paint.Fill(dst, area, theme.Background)
	body := area
	label := page.Notice
	if label == "" && focus >= layout.Navigation && focus < len(page.Rows) {
		row := page.Rows[focus]
		label = row.Summary
		cardWidth := theme.FilmTileWidth - 2*theme.FilmTileInset
		if s.fonts.Width(theme.FilmLabelSize, row.Title) > cardWidth {
			s.line(dst, area, theme.FilmSummaryTop, theme.FilmLabelSize, row.Title, false)
			body.Min.Y = theme.FilmSummaryTop + theme.FilmSummaryLine - theme.FilmLabelSize
		}
	}
	lines := s.fonts.Wrap(theme.FilmLabelSize, body.Dx(), label)
	for i, line := range lines[:min(len(lines), 2)] {
		s.line(dst, body, body.Min.Y+theme.FilmLabelSize+i*theme.FilmSummaryLine, theme.FilmLabelSize, line, true)
	}
	return area
}

func (s *Screen) line(dst *image.RGBA, area image.Rectangle, baseline, size int, label string, secondary bool) {
	if s.fonts.Width(size, label) > area.Dx() {
		runes := []rune(label)
		for len(runes) > 0 && s.fonts.Width(size, string(runes)+"…") > area.Dx() {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + "…"
	}
	ink := theme.Text
	if secondary {
		ink = theme.Secondary
	}
	s.fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(area.Min.X, baseline), size, ink, label)
}

func tile(col, top, bottom int) image.Rectangle {
	x := theme.Left + col*(theme.FilmTileWidth+theme.FilmGap)
	return image.Rect(x, top, x+theme.FilmTileWidth, bottom)
}

func surface(dst *image.RGBA, box image.Rectangle, focused bool) {
	paint.Fill(dst, box, theme.Background)
	if focused {
		paint.Outlined(dst, box, theme.RowRadius, theme.FocusRing, theme.Focus, theme.FocusSurface)
	} else {
		paint.Rounded(dst, box, theme.RowRadius, theme.SelectedSurface)
	}
}
