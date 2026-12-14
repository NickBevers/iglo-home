package musicbrowse

import (
	"fmt"
	"image"
	"strconv"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/headersearch"
	"github.com/NickBevers/iglo-home/internal/ui/musicalbum"
	"github.com/NickBevers/iglo-home/internal/ui/musiccover"
	"github.com/NickBevers/iglo-home/internal/ui/musicdiscovery"
	"github.com/NickBevers/iglo-home/internal/ui/musicqueue"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Screen struct {
	regular, bold *text.Fonts
	icons         *brandicon.Set
}

func New() (*Screen, error) {
	regular, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return nil, err
	}
	return &Screen{regular, bold, icons}, nil
}

func (s *Screen) Draw(dst *image.RGBA, page browser.Page, l Layout, focus int, now time.Time) image.Rectangle {
	if l.Queue != nil {
		panel := musicqueue.Panel(dst)
		if l.Queue.Opening {
			musicqueue.Shade(dst)
			panel = dst.Bounds()
		}
		if l.Queue.Actions {
			top := theme.MusicQueueHeaderTop
			header := image.Rect(l.left(), top, theme.Right, l.top())
			heading := theme.MusicBrowseHeading
			s.line(dst, s.bold, header, top+heading/3, theme.MinText, "Queue"+theme.Separator+"Actions", true)
			s.line(dst, s.bold, header, top+4*heading/3, theme.HeaderSize, page.Title, false)
			s.line(dst, s.regular, header, top+7*heading/3, theme.MinText, l.Queue.Artist, true)
			s.line(dst, s.regular, header, l.top()-theme.MusicControlGap, theme.MinText, page.Notice, false)
		} else {
			s.drawQueue(dst, page, l, focus)
		}
		if len(l.Shelves) > 0 {
			s.DrawBody(dst, page, l, focus)
		}
		return panel
	}
	paint.Fill(dst, dst.Bounds(), theme.MusicBackground)
	s.drawHeader(dst, page.Title, l)
	s.DrawTime(dst, now)
	if l.HeaderSearch {
		s.DrawSearch(dst, page, l, focus)
	}
	if l.Album != nil {
		musicalbum.Draw(dst, *l.Album, page.Thumbnails[l.Album.ArtKey], s.regular, s.bold)
	}
	if l.Discovery != nil {
		musicdiscovery.DrawHero(dst, *l.Discovery, page.Thumbnails[l.Discovery.ArtKey], s.regular, s.bold)
	}
	if len(l.Shelves) > 0 && page.Notice != "" {
		x := theme.Left + s.bold.Width(theme.HeaderSize, page.Title) + 2*theme.MusicBrowseGap
		noticeBox := image.Rect(x, theme.SafeY, theme.SectionHeaderRight/2, theme.HeaderBaseline+theme.HeaderSpacing)
		s.line(dst, s.regular, noticeBox, theme.SectionHeaderCenterY, theme.MinText, page.Notice, true)
	}
	s.drawNav(dst, page, l, focus)
	s.DrawBody(dst, page, l, focus)
	return dst.Bounds()
}

func (s *Screen) drawHeader(dst *image.RGBA, title string, l Layout) {
	header := image.Rect(theme.Left, theme.SafeY, theme.SectionSearchLeft-theme.SettingsGearGap, theme.HeaderBaseline+theme.HeaderSpacing)
	head := dst.SubImage(header).(*image.RGBA)
	breadcrumb := "‹ Home" + theme.Separator
	if title != "Iglo Music" {
		breadcrumb += "Iglo Music" + theme.Separator
	}
	if l.Discovery != nil {
		breadcrumb += l.Discovery.Kind + "s" + theme.Separator
	}
	at := image.Pt(header.Min.X, theme.HeaderBaseline)
	s.regular.Draw(head, at, theme.HeaderSize, theme.MusicMuted, breadcrumb)
	at.X += s.regular.Width(theme.HeaderSize, breadcrumb)
	titleBox := image.Rect(at.X, header.Min.Y, header.Max.X, header.Max.Y)
	center := theme.HeaderBaseline - s.bold.CenteredBaseline(theme.HeaderSize, 0, title)
	s.line(head, s.bold, titleBox, center, theme.HeaderSize, title, false)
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
	top := theme.MusicBrowseTabsTop
	if l.Discovery != nil {
		top = l.top() - theme.MusicBrowseGap - theme.MusicDiscoveryInset - theme.MusicBrowseTabsHeight
	}
	area := image.Rect(l.left(), top, theme.Right, top+theme.MusicBrowseTabsHeight)
	x := area.Min.X
	if l.Discovery != nil {
		x += theme.MusicDiscoveryInset
	} else {
		paint.Fill(dst, area, theme.MusicBackground)
	}
	end := l.tabCount()

	for i, row := range page.Rows[:end] {
		icon := actionIcon(row.Kind)
		width := s.bold.Width(theme.MinText, row.Title) + 4*theme.MusicBrowseInset
		if icon != nil {
			width += theme.MusicActionIconSize + theme.MusicActionIconGap
		}
		box := image.Rect(x, area.Min.Y, x+width, area.Max.Y)
		ink := theme.MusicText
		drawPill(dst, box, i == focus)
		label := image.Rect(box.Min.X+2*theme.MusicBrowseInset, box.Min.Y, box.Max.X-2*theme.MusicBrowseInset, box.Max.Y)
		if icon != nil {
			icon(dst, image.Pt(label.Min.X+theme.MusicActionIconSize/2, box.Min.Y+box.Dy()/2), ink)
			label.Min.X += theme.MusicActionIconSize + theme.MusicActionIconGap
		}
		s.bold.Draw(dst, image.Pt(label.Min.X, s.bold.CenteredBaseline(theme.MinText, box.Min.Y+box.Dy()/2, row.Title)), theme.MinText, ink, row.Title)
		x = box.Max.X + theme.MusicBrowseGap
	}
	return area
}

func browseArea(l Layout) image.Rectangle {
	return image.Rect(l.left(), l.top(), theme.Right, theme.Bottom)
}

// DrawBody refreshes the scrollable shelves while leaving the header in place.
func (s *Screen) DrawBody(dst *image.RGBA, page browser.Page, l Layout, focus int) image.Rectangle {
	area := browseArea(l)
	paint.Fill(dst, area, theme.MusicBackground)
	if len(l.Shelves) == 0 || len(page.Rows) == l.Nav {
		if l.HeaderSearch && l.Queue == nil && page.Notice != "" {
			s.drawLibraryStatus(dst, area, page.Notice)
			return area
		}
		s.line(dst, s.bold, area, area.Min.Y+theme.MusicBrowseHeading/2, theme.StatusSize, page.Notice, false)
		return area
	}
	body := dst.SubImage(area).(*image.RGBA)
	scroll := l.Scroll(focus)
	l.Walk(func(shelf Shelf, y int) {
		top := area.Min.Y + y - scroll
		first, end := shelf.visibleWithin(y, scroll, l.bodyFocus(focus), area.Dy())
		if shelf.Title != "" && top+theme.MusicBrowseHeading > area.Min.Y && top < area.Max.Y {
			center := top + theme.MusicBrowseHeading/3
			s.line(body, s.bold, area, center, theme.StatusSize, shelf.Title, false)
			if shelf.RowsPerColumn > 0 && shelf.End-shelf.Start > shelf.Columns*shelf.RowsPerColumn {
				count := fmt.Sprintf("%d–%d of %d", first-shelf.Start+1, end-shelf.Start, shelf.End-shelf.Start)
				width := s.regular.Width(theme.MinText, count)
				label := image.Rect(area.Max.X-width, area.Min.Y, area.Max.X, area.Max.Y)
				s.line(body, s.regular, label, center, theme.MinText, count, true)
			}
		}
		for index := first; index < end; index++ {
			s.drawRow(body, page.Rows[index], page.Thumbnails[page.Rows[index].ArtKey], shelf, top+shelf.heading(), index, focus, l.bodyFocus(focus), l.Queue)
		}
	})
	return area
}

func (s *Screen) DrawSearch(dst *image.RGBA, page browser.Page, l Layout, focus int) image.Rectangle {
	return headersearch.Draw(dst, focus == l.SearchIndex() && !page.HeaderFocused)
}

func (s *Screen) DrawFocus(dst *image.RGBA, page browser.Page, l Layout, previous, focus int) []image.Rectangle {
	var damage []image.Rectangle
	if l.HeaderSearch && (previous == l.SearchIndex() || focus == l.SearchIndex()) {
		damage = append(damage, s.DrawSearch(dst, page, l, focus))
	}
	if l.Queue != nil && !l.Queue.Actions && (previous < l.Nav || focus < l.Nav || previous == l.Nav+l.Queue.Count || focus == l.Nav+l.Queue.Count) {
		damage = append(damage, s.drawQueue(dst, page, l, focus))
	}
	if previous < l.tabCount() || focus < l.tabCount() {
		damage = append(damage, s.drawNav(dst, page, l, focus))
	}
	if l.Scroll(previous) != l.Scroll(focus) || l.horizontalChanged(previous, focus) {
		return append(damage, s.DrawBody(dst, page, l, focus))
	}
	return append(damage, s.drawMatching(dst, page, l, focus, func(i int) bool { return i == previous || i == focus })...)
}

func (s *Screen) DrawArtwork(dst *image.RGBA, page browser.Page, l Layout, focus int, key string) []image.Rectangle {
	if l.Album != nil && key == l.Album.ArtKey {
		return []image.Rectangle{musicalbum.DrawCover(dst, page.Thumbnails[key])}
	}
	var damage []image.Rectangle
	if l.Discovery != nil && key == l.Discovery.ArtKey {
		damage = append(damage, musicdiscovery.DrawHero(dst, *l.Discovery, page.Thumbnails[key], s.regular, s.bold))
		damage = append(damage, s.drawNav(dst, page, l, focus))
	}
	return append(damage, s.drawMatching(dst, page, l, focus, func(i int) bool { return page.Rows[i].ArtKey == key })...)
}

func (s *Screen) drawMatching(dst *image.RGBA, page browser.Page, l Layout, focus int, match func(int) bool) []image.Rectangle {
	var damage []image.Rectangle
	area := browseArea(l)
	body := dst.SubImage(area).(*image.RGBA)
	scroll := l.Scroll(focus)
	l.Walk(func(shelf Shelf, y int) {
		first, end := shelf.visibleWithin(y, scroll, l.bodyFocus(focus), area.Dy())
		for index := first; index < end; index++ {
			if match(index) {
				row := page.Rows[index]
				damage = append(damage, s.drawRow(body, row, page.Thumbnails[row.ArtKey], shelf, area.Min.Y+y-scroll+shelf.heading(), index, focus, l.bodyFocus(focus), l.Queue))
			}
		}
	})
	return damage
}

func (s *Screen) drawRow(dst *image.RGBA, row browser.Row, cover image.Image, shelf Shelf, y, index, focus, bodyFocus int, queue *musicqueue.Info) image.Rectangle {
	rowIndex, column := shelf.position(index, bodyFocus)
	width := (dst.Bounds().Dx() - (shelf.Columns-1)*theme.MusicBrowseGap) / shelf.Columns
	x := dst.Bounds().Min.X + column*(width+theme.MusicBrowseGap)
	y += rowIndex * shelf.pitch()
	box := image.Rect(x, y, x+width, y+shelf.height())
	if shelf.Directory != "" {
		info := musicdiscovery.Info{Title: row.Title, Summary: row.Detail, Kind: shelf.Directory}
		return musicdiscovery.DrawCard(dst, box, info, cover, index == focus, s.regular, s.bold)
	}
	current := queue != nil && index == queue.Current
	if current && index != focus {
		paint.Fill(dst, box, theme.MusicBackground)
		paint.Outlined(dst, box, theme.RowRadius, theme.HintCapBorder, theme.MusicMint, theme.MusicRaised)
	} else {
		browseSurface(dst, box, index == focus)
	}
	inner := box.Inset(theme.MusicBrowseInset)
	if shelf.Cards {
		side := min(inner.Dx(), theme.MusicBrowseCoverHeight)
		left := inner.Min.X + (inner.Dx()-side)/2
		art := image.Rect(left, inner.Min.Y, left+side, inner.Min.Y+side)
		if row.Kind == "Playlist" && cover == nil {
			paint.Rounded(dst, art, theme.RowRadius, theme.MusicRaised)
			s.icons.Draw(dst, art.Inset((art.Dx()-theme.MusicBrowsePlaylistMark)/2), brandicon.Music)
		} else {
			musiccover.Draw(dst, art, cover)
		}
		s.line(dst, s.bold, inner, art.Max.Y+theme.MinText/2+theme.MusicBrowseInset, theme.MinText, row.Title, false)
		s.line(dst, s.regular, inner, art.Max.Y+3*theme.MinText/2+theme.MusicBrowseGap, theme.MinText, row.Detail, true)
		return box.Intersect(dst.Bounds())
	}
	if row.Kind == "Track" && queue == nil {
		inner.Min.X, inner.Max.X = box.Min.X+theme.MusicBrowseTrackInset, box.Max.X-theme.MusicBrowseTrackInset
	}
	mid := box.Min.Y + box.Dy()/2
	if shelf.Numbered {
		digits := max(2, len(strconv.Itoa(shelf.End-shelf.Start)))
		number := fmt.Sprintf("%02d", index-shelf.Start+1)
		width := digits * s.bold.Width(theme.MinText, "0")
		s.line(dst, s.bold, image.Rect(inner.Min.X, inner.Min.Y, inner.Min.X+width, inner.Max.Y), mid, theme.MinText, number, false)
		inner.Min.X += width + theme.MusicBrowseGap
	}
	if row.ArtKey != "" {
		art := image.Rect(inner.Min.X, inner.Min.Y, inner.Min.X+inner.Dy(), inner.Max.Y)
		musiccover.Draw(dst, art, cover)
		inner.Min.X = art.Max.X + theme.MusicBrowseGap
	}
	if row.Kind == "Track" {
		width := s.regular.Width(theme.MinText, row.Summary)
		end := image.Rect(inner.Max.X-width, inner.Min.Y, inner.Max.X, inner.Max.Y)
		s.line(dst, s.regular, end, box.Min.Y+box.Dy()/2, theme.MinText, row.Summary, true)
		inner.Max.X = end.Min.X - theme.MusicBrowseGap
	}
	if current {
		status := "Current"
		if queue.Playing {
			status = "Playing"
		}
		width := s.bold.Width(theme.MinText, status)
		x := max(inner.Min.X, inner.Max.X-width)
		s.bold.Draw(dst, image.Pt(x, s.bold.CenteredBaseline(theme.MinText, mid, status)), theme.MinText, theme.MusicMint, status)
		inner.Max.X = x - theme.MusicBrowseGap
	}
	if row.Detail == "" {
		s.line(dst, s.bold, inner, mid, theme.MinText, row.Title, false)
	} else {
		s.line(dst, s.bold, inner, mid-theme.MinText/2-2, theme.MinText, row.Title, false)
		s.line(dst, s.regular, inner, mid+theme.MinText/2+4, theme.MinText, row.Detail, true)
	}
	return box.Intersect(dst.Bounds())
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

func (s *Screen) drawQueue(dst *image.RGBA, page browser.Page, l Layout, focus int) image.Rectangle {
	area := musicqueue.Draw(dst, *l.Queue, focus, s.regular, s.bold)
	hint := page.Notice
	if hint == "" {
		hint = "Back to close"
		if focus >= l.Nav && focus < l.Nav+l.Queue.Count {
			hint = "OK for track actions  ·  " + hint
		}
	}
	s.line(dst, s.regular, area, area.Max.Y-theme.MusicControlGap, theme.MinText, hint, true)
	return area
}

func drawPill(dst *image.RGBA, box image.Rectangle, focus bool) {
	edge, width, fill := theme.DashboardBorder, theme.HintCapBorder, theme.MusicSurface
	if focus {
		edge, width, fill = theme.Focus, theme.FocusRing, theme.MusicRaised
	}
	paint.Outlined(dst, box, box.Dy()/2, width, edge, fill)
}
