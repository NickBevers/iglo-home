package musicbrowse

import (
	"image"
	"image/draw"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Screen struct{ regular, bold *text.Fonts }

func New() (*Screen, error) {
	regular, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	return &Screen{regular, bold}, nil
}

func (s *Screen) Draw(dst *image.RGBA, page browser.Page, l Layout, focus int, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.MusicBackground)
	s.bold.Draw(dst, image.Pt(theme.Left, theme.HeaderBaseline), theme.HeaderSize, theme.MusicText, page.Title)
	s.DrawTime(dst, now)
	if len(l.Shelves) > 0 && page.Notice != "" {
		x := theme.Left + s.bold.Width(theme.HeaderSize, page.Title) + 2*theme.MusicBrowseGap
		noticeBox := image.Rect(x, theme.SafeY, theme.SectionHeaderRight/2, theme.HeaderBaseline+theme.HeaderSpacing)
		s.line(dst, s.regular, noticeBox, theme.SectionHeaderCenterY, theme.MinText, page.Notice, true)
	}
	s.drawNav(dst, page, l, focus)
	s.drawBrowse(dst, page, l, focus)
	return dst.Bounds()
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	right := theme.SectionHeaderRight
	area := image.Rect(right-theme.FilmClockWidth, theme.SafeY, right, theme.HeaderBaseline+theme.HeaderSpacing)
	paint.Fill(dst, area, theme.MusicBackground)
	clock := now.Format(theme.ClockFormat)
	topbarY := s.bold.CenteredBaseline(theme.StatusSize, theme.SectionHeaderCenterY, clock)
	s.bold.Draw(dst, image.Pt(right-s.bold.Width(theme.StatusSize, clock), topbarY), theme.StatusSize, theme.MusicText, clock)
	return area
}

func (s *Screen) drawNav(dst *image.RGBA, page browser.Page, l Layout, focus int) image.Rectangle {
	area := image.Rect(theme.Left, theme.MusicBrowseTabsTop, theme.Right, theme.MusicBrowseTabsTop+theme.MusicBrowseTabsHeight)
	paint.Fill(dst, area, theme.MusicBackground)
	x := area.Min.X
	for i, row := range page.Rows[:l.Nav] {
		width := s.bold.Width(theme.MinText, row.Title) + 4*theme.MusicBrowseInset
		box := image.Rect(x, area.Min.Y, x+width, area.Max.Y)
		browseSurface(dst, box, i == focus)
		label := image.Rect(box.Min.X+2*theme.MusicBrowseInset, box.Min.Y, box.Max.X-2*theme.MusicBrowseInset, box.Max.Y)
		s.line(dst, s.bold, label, box.Min.Y+box.Dy()/2, theme.MinText, row.Title, false)
		x = box.Max.X + theme.MusicBrowseGap
	}
	return area
}

func browseArea() image.Rectangle {
	return image.Rect(theme.Left, theme.MusicBrowseTop, theme.Right, theme.Bottom)
}

func (s *Screen) drawBrowse(dst *image.RGBA, page browser.Page, l Layout, focus int) image.Rectangle {
	area := browseArea()
	paint.Fill(dst, area, theme.MusicBackground)
	if len(l.Shelves) == 0 || len(page.Rows) == l.Nav {
		s.line(dst, s.bold, area, area.Min.Y+theme.MusicBrowseHeading/2, theme.StatusSize, page.Notice, false)
		return area
	}
	body := dst.SubImage(area).(*image.RGBA)
	scroll := l.Scroll(focus)
	l.Walk(func(shelf Shelf, y int) {
		top := area.Min.Y + y - scroll
		if shelf.Title != "" && top+theme.MusicBrowseHeading > area.Min.Y && top < area.Max.Y {
			s.line(body, s.bold, area, top+theme.MusicBrowseHeading/3, theme.StatusSize, shelf.Title, false)
		}
		first, end := shelf.visible(y, scroll)
		for index := first; index < end; index++ {
			s.drawRow(body, page.Rows[index], page.Thumbnails[page.Rows[index].ArtKey], shelf, top+shelf.heading(), index, focus)
		}
	})
	return area
}

func (s *Screen) DrawFocus(dst *image.RGBA, page browser.Page, l Layout, previous, focus int) []image.Rectangle {
	var damage []image.Rectangle
	if previous < l.Nav || focus < l.Nav {
		damage = append(damage, s.drawNav(dst, page, l, focus))
	}
	if l.Scroll(previous) != l.Scroll(focus) {
		return append(damage, s.drawBrowse(dst, page, l, focus))
	}
	return append(damage, s.drawMatching(dst, page, l, focus, func(i int) bool { return i == previous || i == focus })...)
}

func (s *Screen) DrawArtwork(dst *image.RGBA, page browser.Page, l Layout, focus int, key string) []image.Rectangle {
	return s.drawMatching(dst, page, l, focus, func(i int) bool { return page.Rows[i].ArtKey == key })
}

func (s *Screen) drawMatching(dst *image.RGBA, page browser.Page, l Layout, focus int, match func(int) bool) []image.Rectangle {
	var damage []image.Rectangle
	area := browseArea()
	body := dst.SubImage(area).(*image.RGBA)
	scroll := l.Scroll(focus)
	l.Walk(func(shelf Shelf, y int) {
		first, end := shelf.visible(y, scroll)
		for index := first; index < end; index++ {
			if match(index) {
				row := page.Rows[index]
				damage = append(damage, s.drawRow(body, row, page.Thumbnails[row.ArtKey], shelf, area.Min.Y+y-scroll+shelf.heading(), index, focus))
			}
		}
	})
	return damage
}

func (s *Screen) drawRow(dst *image.RGBA, row browser.Row, cover image.Image, shelf Shelf, y, index, focus int) image.Rectangle {
	i := index - shelf.Start
	width := (theme.Right - theme.Left - (shelf.Columns-1)*theme.MusicBrowseGap) / shelf.Columns
	x := theme.Left + i%shelf.Columns*(width+theme.MusicBrowseGap)
	y += i / shelf.Columns * shelf.pitch()
	box := image.Rect(x, y, x+width, y+shelf.height())
	browseSurface(dst, box, index == focus)
	inner := box.Inset(theme.MusicBrowseInset)
	if shelf.Cards {
		side := min(inner.Dx(), theme.MusicBrowseCoverHeight)
		left := inner.Min.X + (inner.Dx()-side)/2
		art := image.Rect(left, inner.Min.Y, left+side, inner.Min.Y+side)
		s.drawCover(dst, art, cover)
		s.line(dst, s.bold, inner, art.Max.Y+theme.MinText/2+theme.MusicBrowseInset, theme.MinText, row.Title, false)
		s.line(dst, s.regular, inner, art.Max.Y+3*theme.MinText/2+theme.MusicBrowseInset, theme.MinText, row.Detail, true)
		return box.Intersect(dst.Bounds())
	}
	if row.ArtKey != "" {
		art := image.Rect(inner.Min.X, inner.Min.Y, inner.Min.X+inner.Dy(), inner.Max.Y)
		s.drawCover(dst, art, cover)
		inner.Min.X = art.Max.X + theme.MusicBrowseGap
	}
	if row.Kind == "Track" {
		dot := theme.MusicBrowseDot
		x := inner.Max.X - 5*dot
		for i := range 3 {
			left := x + 2*i*dot
			top := box.Min.Y + (box.Dy()-dot)/2
			paint.Rounded(dst, image.Rect(left, top, left+dot, top+dot), dot/2, theme.MusicMuted)
		}
		end := image.Rect(x-theme.MusicBrowseGap-s.regular.Width(theme.MinText, row.Summary), inner.Min.Y, x-theme.MusicBrowseGap, inner.Max.Y)
		s.line(dst, s.regular, end, box.Min.Y+box.Dy()/2, theme.MinText, row.Summary, true)
		inner.Max.X = end.Min.X - theme.MusicBrowseGap
	}
	mid := box.Min.Y + box.Dy()/2
	if row.Detail == "" {
		s.line(dst, s.bold, inner, mid, theme.MinText, row.Title, false)
	} else {
		s.line(dst, s.bold, inner, mid-theme.MinText/2-2, theme.MinText, row.Title, false)
		s.line(dst, s.regular, inner, mid+theme.MinText/2+4, theme.MinText, row.Detail, true)
	}
	return box.Intersect(dst.Bounds())
}

func (s *Screen) drawCover(dst *image.RGBA, box image.Rectangle, cover image.Image) {
	if cover != nil {
		if cover.Bounds().Size() == box.Size() {
			draw.Draw(dst, box, cover, cover.Bounds().Min, draw.Src)
		} else {
			artwork.FillClipped(dst, box, cover)
		}
		return
	}
	paint.Rounded(dst, box, theme.RowRadius, theme.MusicRaised)
	unit := theme.MusicBrowseDot
	x, y := box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2
	paint.Rounded(dst, image.Rect(x-3*unit, y+unit, x+unit, y+4*unit), unit, theme.MusicMuted)
	paint.Fill(dst, image.Rect(x, y-4*unit, x+unit, y+2*unit), theme.MusicMuted)
	paint.Fill(dst, image.Rect(x, y-4*unit, x+3*unit, y-3*unit), theme.MusicMuted)
}

func (s *Screen) line(dst *image.RGBA, fonts *text.Fonts, box image.Rectangle, center, size int, value string, muted bool) {
	ink := theme.MusicText
	if muted {
		ink = theme.MusicMuted
	}
	if value == "" || box.Intersect(dst.Bounds()).Empty() {
		return
	}
	for r := []rune(value); fonts.Width(size, value) > box.Dx() && len(r) > 0; {
		r = r[:len(r)-1]
		value = string(r) + "…"
	}
	fonts.Draw(dst.SubImage(box).(*image.RGBA), image.Pt(box.Min.X, fonts.CenteredBaseline(size, center, value)), size, ink, value)
}

func browseSurface(dst *image.RGBA, box image.Rectangle, focus bool) {
	fill, edge, width := theme.MusicSurface, theme.DashboardBorder, theme.HintCapBorder
	if focus {
		fill, edge, width = theme.MusicRaised, theme.Focus, theme.FocusRing
	}
	paint.Fill(dst, box, theme.MusicBackground)
	paint.Outlined(dst, box, theme.RowRadius, width, edge, fill)
}
