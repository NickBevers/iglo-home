// Package filmgallery draws the Films and series landing page and poster grid.
package filmgallery

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/categoryrail"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
	"github.com/NickBevers/iglo-home/internal/ui/headersearch"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type Screen struct {
	fonts, bold *text.Fonts
	empty       filmempty.Screen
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
	return &Screen{fonts: fonts, bold: bold, empty: filmempty.New(fonts, bold)}, nil
}

func (s *Screen) Draw(dst *image.RGBA, page browser.Page, layout Layout, focus int, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	if layout.HasResultCount() {
		count := fmt.Sprintf("%d matching titles", layout.Total)
		if layout.Total == 1 {
			count = "1 matching title"
		}
		s.fonts.Draw(dst, image.Pt(theme.SectionMetadataRight-s.fonts.Width(theme.MinText, count), s.fonts.CenteredBaseline(theme.MinText, theme.SectionHeaderCenterY, count)),
			theme.MinText, theme.Secondary, count)
	} else {
		s.DrawTime(dst, now)
	}
	s.DrawContents(dst, page, layout, focus)
	return dst.Bounds()
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	area := image.Rect(theme.SectionHeaderRight-theme.FilmClockWidth, theme.SafeY, theme.SectionHeaderRight, theme.HeaderBaseline+theme.HeaderSpacing)
	paint.Fill(dst, area, theme.Background)
	label := now.Format(theme.ClockFormat)
	at := image.Pt(theme.SectionHeaderRight-s.bold.Width(theme.StatusSize, label), s.bold.CenteredBaseline(theme.StatusSize, theme.SectionHeaderCenterY, label))
	s.bold.Draw(dst, at, theme.StatusSize, theme.Text, label)
	return area
}

// DrawContents updates a category without touching the top right clock.
func (s *Screen) DrawContents(dst *image.RGBA, page browser.Page, layout Layout, focus int) []image.Rectangle {
	if layout.Series != nil {
		return s.drawSeries(dst, page, layout, focus)
	}
	headingRight := theme.Right - theme.ClockWidth
	if layout.SideRail {
		headingRight = theme.FilmRailHeadingRight
	}
	header := image.Rect(theme.Left, theme.SafeY, headingRight, theme.FilmNavTop)
	paint.Fill(dst, header, theme.Background)
	var countArea image.Rectangle
	if layout.SideRail {
		parent := "‹ Home" + theme.Separator + page.Section
		if page.Title == page.Section {
			s.line(dst, header, theme.HeaderBaseline, theme.HeaderSize, parent, false)
		} else {
			page.Section = parent
			s.drawHeading(dst.SubImage(header).(*image.RGBA), page)
		}
		countArea = image.Rect(header.Max.X, theme.SafeY, theme.SectionSearchLeft-theme.SettingsGearGap, theme.FilmNavTop)
		paint.Fill(dst, countArea, theme.Background)
		first, end := layout.Visible(len(page.Rows), focus)
		s.drawCount(dst, countArea, theme.HeaderBaseline, layout, first, end)
	} else {
		if layout.Results != nil {
			page.Section = "‹ Search"
		} else if layout.Empty != nil {
			page.Title = page.Section
		}
		s.drawHeading(dst.SubImage(header).(*image.RGBA), page)
	}
	damage := []image.Rectangle{header, s.drawNav(dst, page, layout, focus), s.drawShelf(dst, page, layout, focus)}
	if !countArea.Empty() {
		damage = append(damage, countArea)
	}
	if layout.HasHeaderSearch() {
		damage = append(damage, s.DrawSearch(dst, page, layout, focus))
	}
	return damage
}

func (s *Screen) DrawFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	if layout.Series != nil {
		return s.drawSeriesFocus(dst, page, layout, previous, focus)
	}
	var damage []image.Rectangle
	if previous < layout.Navigation || focus < layout.Navigation {
		damage = append(damage, s.drawNav(dst, page, layout, focus))
		if layout.HasHeaderSearch() && (previous == layout.SearchIndex() || focus == layout.SearchIndex()) {
			damage = append(damage, s.DrawSearch(dst, page, layout, focus))
		}
	}
	before, _ := layout.Visible(len(page.Rows), previous)
	first, end := layout.Visible(len(page.Rows), focus)
	if before != first {
		if layout.SideRail {
			area := image.Rect(theme.FilmRailHeadingRight, theme.SafeY, theme.SectionSearchLeft-theme.SettingsGearGap, theme.FilmNavTop)
			paint.Fill(dst, area, theme.Background)
			s.drawCount(dst, area, theme.HeaderBaseline, layout, first, end)
			damage = append(damage, area)
		}
		return append(damage, s.drawShelf(dst, page, layout, focus))
	}
	if layout.Cards == Squares {
		damage = append(damage, s.drawCaption(dst, page, layout, focus))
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
	if layout.Series != nil && layout.Series.Poster == key {
		damage = append(damage, s.drawSeriesPoster(dst, page.Thumbnails[key], layout.Series))
	}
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
	if layout.SideRail {
		return categoryrail.Draw(dst, s.fonts, s.bold, page.Rows[:layout.SearchIndex()], layout.NavFirst, layout.Active, focus)
	}
	area := image.Rect(theme.Left, theme.FilmNavTop, theme.Right, theme.FilmNavTop+theme.FilmNavHeight)
	if layout.Navigation == 0 {
		return image.Rectangle{}
	}
	paint.Fill(dst, area, theme.Background)
	if layout.Empty != nil && layout.Empty.Action != "" {
		return area
	}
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
	if search >= 0 && !layout.HeaderSearch {
		box := image.Rect(area.Max.X-theme.FilmNavSearchWidth, area.Min.Y, area.Max.X, area.Max.Y)
		s.navButton(dst, box, page.Rows[search].Title, search == focus, false)
	}
	return area
}

func (s *Screen) DrawSearch(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	search := layout.SearchIndex()
	return headersearch.Draw(dst, focus == search && !page.HeaderFocused)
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
	area := image.Rect(layout.contentLeft(), layout.shelfTop(), theme.Right, theme.FilmGridBottom)
	paint.Fill(dst, area, theme.Background)
	if layout.Landing != nil {
		s.drawLanding(dst, page, layout, focus)
		return area
	}
	first, end := layout.Visible(len(page.Rows), focus)
	if first == end {
		state := filmempty.State{Heading: page.Title, Title: page.Notice}
		if layout.Empty != nil {
			state = *layout.Empty
		}
		if state.Title == "" {
			state.Title = "No titles yet"
		}
		box := image.Rect(area.Min.X, theme.FilmEmptyTop, area.Max.X, theme.FilmEmptyTop+theme.FilmEmptyHeight)
		if layout.SideRail {
			center := dst.Bounds().Min.Add(dst.Bounds().Size().Div(2))
			box = image.Rect(center.X-theme.FilmEmptyCenteredWidth/2, center.Y-theme.FilmEmptyHeight/2,
				center.X+theme.FilmEmptyCenteredWidth/2, center.Y+theme.FilmEmptyHeight/2)
			state.Heading = ""
			state.Status = ""
		}
		s.empty.Draw(dst, box, state, state.Action != "" && focus == 0)
	} else if layout.Results != nil {
		s.drawResultHeadings(dst, layout.Results, first, end)
	} else if layout.Cards == Squares {
		s.drawCaption(dst, page, layout, focus)
	} else if page.Section == "Games" && page.Notice != "" {
		s.line(dst, area, area.Min.Y+theme.MinText, theme.MinText, page.Notice, true)
	} else if !layout.SideRail {
		s.drawCount(dst, area, area.Min.Y+theme.MinText, layout, first, end)
	}
	for i := first; i < end; i++ {
		s.drawCard(dst, page, layout, i, first, i == focus)
	}
	return area
}

// Keep the full title readable when it does not fit under a square cover.
func (s *Screen) drawCaption(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := image.Rect(layout.contentLeft(), layout.shelfTop(), theme.Right, layout.gridTop()+theme.MinText)
	paint.Fill(dst, area, theme.Background)
	label := page.Notice
	if label == "" && focus >= layout.Navigation && focus < len(page.Rows) {
		label = page.Rows[focus].Title
	}
	baseline := s.fonts.CenteredBaseline(theme.FilmLabelSize, (area.Min.Y+area.Max.Y)/2, label)
	s.line(dst, area, baseline, theme.FilmLabelSize, label, false)
	return area
}

func (s *Screen) drawCount(dst *image.RGBA, area image.Rectangle, baseline int, layout Layout, first, end int) {
	if layout.Total <= 0 || first >= end {
		return
	}
	count := fmt.Sprintf("%d–%d of %d titles", layout.Offset+first-layout.Navigation+1,
		min(layout.Total, layout.Offset+end-layout.Navigation), layout.Total)
	if layout.SideRail {
		baseline = s.fonts.CenteredBaseline(theme.MinText, theme.SectionHeaderCenterY, count)
	}
	x := area.Max.X - s.fonts.Width(theme.MinText, count)
	s.fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(x, baseline), theme.MinText, theme.Secondary, count)
}

func (s *Screen) line(dst *image.RGBA, area image.Rectangle, baseline, size int, label string, secondary bool) {
	ink := theme.Text
	if secondary {
		ink = theme.Secondary
	}
	s.lineInk(dst, area, baseline, size, label, ink)
}

func (s *Screen) lineInk(dst *image.RGBA, area image.Rectangle, baseline, size int, label string, ink color.RGBA) {
	lineFace(s.fonts, dst, area, baseline, size, label, ink)
}

func lineFace(face *text.Fonts, dst *image.RGBA, area image.Rectangle, baseline, size int, label string, ink color.RGBA) {
	if area.Empty() {
		return
	}
	if face.Width(size, label) > area.Dx() {
		characters := []rune(label)
		for len(characters) > 0 && face.Width(size, string(characters)+"…") > area.Dx() {
			characters = characters[:len(characters)-1]
		}
		label = string(characters) + "…"
	}
	face.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(area.Min.X, baseline), size, ink, label)
}

func surface(dst *image.RGBA, box image.Rectangle, focused bool) {
	paint.Fill(dst, box, theme.Background)
	if focused {
		paint.Outlined(dst, box, theme.RowRadius, theme.FocusRing, theme.Focus, theme.FocusSurface)
	} else {
		paint.Outlined(dst, box, theme.RowRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)
	}
}
