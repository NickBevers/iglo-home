package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

type Series struct {
	Poster, Metadata, Overview string
	ActionCount                int
}

func (l Layout) moveSeries(count, focus int, key input.Kind) int {
	first := l.Navigation + l.Series.ActionCount
	switch {
	case focus < l.Navigation:
		switch key {
		case input.Left:
			if focus > 0 {
				return focus - 1
			}
			if l.Series.ActionCount > 0 {
				return l.Navigation
			}
		case input.Right:
			return min(focus+1, l.Navigation-1)
		case input.Down:
			if count > first {
				return max(first, min(count-1, l.GridFocus))
			}
		}
	case focus < first:
		switch key {
		case input.Up:
			return max(l.Navigation, focus-1)
		case input.Down:
			return min(first-1, focus+1)
		case input.Right:
			if l.Navigation > 0 {
				return l.Active
			}
		}
	default:
		switch key {
		case input.Left:
			if l.Series.ActionCount > 0 {
				return l.Navigation
			}
		case input.Up:
			if focus > first {
				return focus - 1
			}
			if l.Navigation > 0 {
				return l.Active
			}
		case input.Down, input.Right:
			return min(count-1, focus+1)
		}
	}
	return focus
}

func seriesTabArea() image.Rectangle {
	return image.Rect(theme.FilmSeriesEpisodesLeft, theme.FilmSeriesTop, theme.Right, theme.FilmSeriesTop+theme.FilmNavHeight)
}

func (s *Screen) drawSeries(dst *image.RGBA, page browser.Page, layout Layout, focus int) []image.Rectangle {
	header := image.Rect(theme.Left, theme.SafeY, theme.SectionSearchLeft-theme.SettingsGearGap, theme.FilmNavTop)
	paint.Fill(dst, header, theme.Background)
	page.Section = "Home" + theme.Separator + page.Section
	s.drawHeading(dst.SubImage(header).(*image.RGBA), page)

	panel := image.Rect(theme.Left, theme.FilmSeriesTop, theme.Left+theme.FilmSeriesWidth, theme.FilmGridBottom)
	paint.Fill(dst, panel, theme.Background)
	s.drawSeriesPoster(dst, page.Thumbnails[layout.Series.Poster], layout.Series)
	top := layout.Series.posterArea().Max.Y + theme.FilmSeriesSummaryGap
	titles := s.bold.Wrap(theme.FilmSeriesTitleSize, panel.Dx(), page.Title)
	for i, title := range titles[:min(2, len(titles))] {
		if i == 1 && len(titles) > 2 {
			title += "…"
		}
		lineFace(s.bold, dst, panel, top+theme.FilmSeriesTitleSize+i*theme.FilmSeriesTitleLine, theme.FilmSeriesTitleSize, title, theme.Text)
	}
	s.line(dst, panel, s.seriesActionTop(page.Title, layout.Series)-theme.FilmSeriesSummaryGap, theme.MinText, layout.Series.Metadata, true)
	for i := layout.Navigation; i < layout.Navigation+layout.Series.ActionCount; i++ {
		s.drawSeriesAction(dst, page, layout, i, i == focus)
	}
	y := s.seriesActionTop(page.Title, layout.Series) + layout.Series.ActionCount*(theme.FilmSeriesActionHeight+theme.FilmSeriesActionGap) + theme.MinText
	if page.Notice != "" && layout.Series.ActionCount > 0 {
		s.line(dst, panel, y, theme.MinText, page.Notice, true)
		y += theme.FilmSeriesSynopsisLine
	}
	if layout.Series.Overview != "" {
		lines := s.fonts.Wrap(theme.MinText, panel.Dx(), layout.Series.Overview)
		visible := max(0, (panel.Max.Y-y)/theme.FilmSeriesSynopsisLine+1)
		for i, line := range lines[:min(visible, len(lines))] {
			if i+1 == visible && visible < len(lines) {
				line += "…"
			}
			s.line(dst, panel, y+i*theme.FilmSeriesSynopsisLine, theme.MinText, line, false)
		}
	}
	return []image.Rectangle{header, panel, s.drawSeriesTabs(dst, page, layout, focus), s.drawSeriesEpisodes(dst, page, layout, focus)}
}

func (s *Screen) drawSeriesFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	var damage []image.Rectangle
	if previous < layout.Navigation || focus < layout.Navigation {
		damage = append(damage, s.drawSeriesTabs(dst, page, layout, focus))
	}
	first, _ := layout.Visible(len(page.Rows), focus)
	before, _ := layout.Visible(len(page.Rows), previous)
	if before != first {
		damage = append(damage, s.drawSeriesEpisodes(dst, page, layout, focus))
	}
	for _, i := range []int{previous, focus} {
		if i >= layout.Navigation && i < layout.Navigation+layout.Series.ActionCount {
			damage = append(damage, s.drawSeriesAction(dst, page, layout, i, i == focus))
		} else if before == first && i >= first && i < len(page.Rows) {
			damage = append(damage, s.drawCard(dst, page, layout, i, first, i == focus))
		}
	}
	return damage
}

func (series *Series) posterArea() image.Rectangle {
	width := theme.FilmSeriesPosterWidth
	if series.Overview != "" {
		width = theme.FilmSeriesCompactWidth
	}
	return image.Rect(theme.Left, theme.FilmSeriesTop, theme.Left+width, theme.FilmSeriesTop+width*3/2)
}

func (s *Screen) drawSeriesPoster(dst *image.RGBA, poster image.Image, series *Series) image.Rectangle {
	area := series.posterArea()
	filmdetail.DrawArtwork(dst, area, poster, theme.Background)
	if poster == nil {
		s.line(dst, area.Inset(theme.FilmTileInset), s.fonts.CenteredBaseline(theme.MinText, area.Min.Y+area.Dy()/2, "No artwork"),
			theme.MinText, "No artwork", true)
	}
	return area
}

func (s *Screen) seriesActionTop(title string, series *Series) int {
	lines := len(s.bold.Wrap(theme.FilmSeriesTitleSize, theme.FilmSeriesWidth, title))
	return series.posterArea().Max.Y + 3*theme.FilmSeriesSummaryGap + min(2, max(1, lines))*theme.FilmSeriesTitleLine + theme.MinText
}

func (s *Screen) drawSeriesAction(dst *image.RGBA, page browser.Page, layout Layout, index int, focused bool) image.Rectangle {
	action := index - layout.Navigation
	y := s.seriesActionTop(page.Title, layout.Series) + action*(theme.FilmSeriesActionHeight+theme.FilmSeriesActionGap)
	box := image.Rect(theme.Left, y, theme.Left+theme.FilmSeriesWidth, y+theme.FilmSeriesActionHeight)
	kind := filmdetail.Play
	if action != 0 {
		kind = filmdetail.Restart
	}
	filmdetail.DrawPlaybackAction(dst, s.bold, box, filmdetail.Action{Label: page.Rows[index].Title, Kind: kind}, action == 0, focused)
	return box
}

func (s *Screen) drawSeriesTabs(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := seriesTabArea()
	paint.Fill(dst, area, theme.Background)
	for i := layout.NavFirst; i < min(layout.Navigation, layout.NavFirst+theme.FilmSeriesNavCount); i++ {
		x := area.Min.X + (i-layout.NavFirst)*(theme.FilmSeriesTabWidth+theme.FilmSeriesNavGap)
		box := image.Rect(x, area.Min.Y, x+theme.FilmSeriesTabWidth, area.Max.Y)
		s.navButton(dst, box, page.Rows[i].Title, i == focus, i == layout.Active)
	}
	return area
}

func (s *Screen) drawSeriesEpisodes(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	area := layout.scrollBounds()
	paint.Fill(dst, area, theme.Background)
	first, end := layout.Visible(len(page.Rows), focus)
	if first == end {
		s.line(dst, area, area.Min.Y+theme.MinText, theme.MinText, page.Notice, true)
	}
	for i := first; i < end; i++ {
		s.drawCard(dst, page, layout, i, first, i == focus)
	}
	return area
}

func (s *Screen) drawSeriesEpisode(dst *image.RGBA, row browser.Row, cover image.Image, visibleIndex int, focused bool) image.Rectangle {
	y := theme.FilmSeriesRowsTop + visibleIndex*(theme.FilmSeriesRowHeight+theme.FilmSeriesRowGap)
	box := image.Rect(theme.FilmSeriesEpisodesLeft, y, theme.Right, y+theme.FilmSeriesRowHeight)
	surface(dst, box, focused)
	inner := box.Inset(theme.FilmSeriesRowInset)
	middle := (inner.Min.Y + inner.Max.Y) / 2
	if row.Kind == "Episode" {
		top := middle - theme.FilmSeriesThumbHeight/2
		art := image.Rect(inner.Min.X, top, inner.Min.X+theme.FilmSeriesThumbWidth, top+theme.FilmSeriesThumbHeight)
		surround := theme.SelectedSurface
		if focused {
			surround = theme.FocusSurface
		}
		filmdetail.DrawArtwork(dst, art, cover, surround)
		s.drawProgress(dst, art, row.Progress)
		inner.Min.X = art.Max.X + theme.FilmSeriesRowTextGap
	}
	meta, ink := row.Summary, theme.Secondary
	if row.Watched {
		meta, ink = "Watched", theme.Ready
	}
	if meta != "" {
		inner.Max.X -= theme.FilmSeriesRowTextGap
		metaArea := inner
		metaArea.Min.X = max(inner.Min.X, inner.Max.X-s.fonts.Width(theme.MinText, meta))
		s.lineInk(dst, metaArea, s.fonts.CenteredBaseline(theme.MinText, middle, meta), theme.MinText, meta, ink)
		inner.Max.X = metaArea.Min.X - theme.FilmSeriesRowTextGap
	}
	if row.Detail == "" {
		lineFace(s.bold, dst, inner, s.bold.CenteredBaseline(theme.FilmSeriesRowTitle, middle, row.Title), theme.FilmSeriesRowTitle, row.Title, theme.Text)
	} else {
		lineFace(s.bold, dst, inner, s.bold.CenteredBaseline(theme.FilmSeriesRowTitle, middle-theme.FilmSeriesRowTitle/2, row.Title), theme.FilmSeriesRowTitle, row.Title, theme.Text)
		s.line(dst, inner, s.fonts.CenteredBaseline(theme.MinText, middle+theme.MinText/2, row.Detail), theme.MinText, row.Detail, true)
	}
	return box
}
