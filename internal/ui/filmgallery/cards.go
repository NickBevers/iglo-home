package filmgallery

import (
	"image"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/consolelogo"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func (s *Screen) drawCard(dst *image.RGBA, page browser.Page, layout Layout, index, first int, focused bool) image.Rectangle {
	row := page.Rows[index]
	cover := page.Thumbnails[row.ArtKey]
	if layout.Series != nil {
		return s.drawSeriesEpisode(dst, row, cover, index-first, focused)
	}
	if layout.Landing != nil {
		return s.drawLandingCard(dst, page, layout, index, focused)
	}
	if layout.Results != nil {
		return s.drawListCard(dst, resultBox(layout.Results, index, first), row, cover, focused, true)
	}
	columns, height, artHeight := layout.Columns(), layout.cardHeight(), theme.FilmPosterHeight
	if layout.Cards == Landscape {
		artHeight = theme.FilmResumeArtHeight
	}
	width := layout.cardWidth(columns)
	visible := index - first
	col, gridRow := visible%columns, visible/columns
	x := layout.contentLeft() + col*(width+theme.FilmGap)
	y := layout.gridTop() + theme.MinText + gridRow*(height+theme.FilmGap)
	box := image.Rect(x, y, x+width, y+height)
	viewport := dst.SubImage(image.Rect(layout.contentLeft(), layout.gridTop(), theme.Right, theme.FilmGridBottom)).(*image.RGBA)
	if layout.Cards == Squares {
		return s.drawGameCard(viewport, box, row, cover, focused)
	}
	if layout.Cards == Consoles && row.Kind == browser.RecentGames {
		return s.drawRecentGames(viewport, box, row.Title, focused)
	}
	if layout.Cards == Consoles && row.ConsoleID != "" {
		return s.drawConsoleCard(viewport, box, row, focused)
	}
	if layout.Cards == Rows || layout.Cards == Consoles {
		return s.drawListCard(viewport, box, row, cover, focused, false)
	}
	return s.drawArtCard(viewport, box, row, cover, artHeight, focused, layout.Cards == Landscape).Intersect(viewport.Bounds())
}

func (s *Screen) drawRecentGames(dst *image.RGBA, box image.Rectangle, title string, focused bool) image.Rectangle {
	if focused {
		paint.Outlined(dst, box, theme.RowRadius, theme.FocusRing, theme.Focus, theme.GameHistoryFocusSurface)
	} else {
		paint.Rounded(dst, box, theme.RowRadius, theme.GameHistorySurface)
	}
	center := box.Min.Add(box.Size().Div(2))
	size := theme.GameHistoryIconSize
	top := center.Y - (size+theme.GameHistoryGap+theme.FilmLabelSize)/2
	if icons, err := brandicon.Load(); err == nil {
		icons.Draw(dst, image.Rect(center.X-size/2, top, center.X+size/2, top+size), brandicon.Games)
	}
	y := top + size + theme.GameHistoryGap + theme.FilmLabelSize/2
	at := image.Pt(center.X-s.bold.Width(theme.FilmLabelSize, title)/2, s.bold.CenteredBaseline(theme.FilmLabelSize, y, title))
	s.bold.Draw(dst, at, theme.FilmLabelSize, theme.Text, title)
	return box.Intersect(dst.Bounds())
}

func (s *Screen) drawConsoleCard(dst *image.RGBA, box image.Rectangle, row browser.Row, focused bool) image.Rectangle {
	if focused {
		paint.Outlined(dst, box, theme.RowRadius, theme.FocusRing, theme.Focus, theme.GameConsoleFocusSurface)
	} else {
		paint.Rounded(dst, box, theme.RowRadius, theme.GameConsoleSurface)
	}
	area := box.Inset(theme.GameConsoleInset)
	photo := image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+theme.GameConsolePhotoHeight)
	consolelogo.DrawPhoto(dst, photo.Inset(theme.GameConsoleLogoInset), row.ConsoleID)
	logoTop := photo.Max.Y + theme.GameConsoleInset/2
	logo := image.Rect(area.Min.X, logoTop, area.Min.X+theme.GameConsoleLogoWidth, logoTop+theme.GameConsoleLogoHeight)
	consolelogo.DrawLogo(dst, logo, row.ConsoleID)
	titleBaseline := logo.Max.Y + theme.FilmLabelSize + theme.GameConsoleInset/2
	lineFace(s.bold, dst, area, titleBaseline, theme.FilmLabelSize, row.Title, theme.Text)
	s.lineInk(dst, area, titleBaseline+theme.MinText+theme.GameConsoleInset/3, theme.MinText, row.Detail, theme.GameConsoleDetail)
	return box.Intersect(dst.Bounds())
}

func (s *Screen) drawGameCard(dst *image.RGBA, box image.Rectangle, row browser.Row, cover image.Image, focused bool) image.Rectangle {
	surface(dst, box, focused)
	inner := box.Inset(theme.GameTileInset)
	art := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+inner.Dx())
	if row.Title != "More" || row.Kind == "Game" {
		if cover == nil {
			s.drawArt(dst, art, nil, "No artwork")
		} else {
			paint.Fill(dst, art, theme.Background)
			artwork.ContainClipped(dst, art, cover)
		}
	}
	titleBaseline := art.Max.Y + theme.FilmLabelSize + theme.GameTileInset
	s.line(dst, inner, titleBaseline, theme.FilmLabelSize, row.Title, false)
	// The last baseline is the inset's edge, so descenders need the inset too.
	below := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, box.Max.Y)
	s.line(dst, below, titleBaseline+theme.MinText+theme.GameTileInset, theme.MinText, row.Detail, true)
	return box.Intersect(dst.Bounds())
}

func (s *Screen) drawArtCard(dst *image.RGBA, box image.Rectangle, row browser.Row, cover image.Image, artHeight int, focused, contain bool) image.Rectangle {
	surface(dst, box, focused)
	inner := box.Inset(theme.FilmTileInset)
	art := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+artHeight)
	placeholder := "No artwork"
	if row.Title == "More" && row.ArtKey == "" {
		placeholder = ""
	}
	if contain && cover != nil {
		s.drawContainedArt(dst, art, cover)
	} else {
		s.drawArt(dst, art, cover, placeholder)
	}
	s.drawProgress(dst, art, row.Progress)
	if row.Watched {
		label := "Watched"
		width := s.fonts.Width(theme.MinText, label)
		tag := image.Rect(art.Max.X-width-3*theme.FilmTileInset, art.Min.Y+theme.FilmTileInset, art.Max.X-theme.FilmTileInset, art.Min.Y+theme.MinText+2*theme.FilmTileInset)
		paint.Rounded(dst, tag, theme.FilmTileInset, theme.MusicSurface)
		s.fonts.Draw(dst, image.Pt(tag.Min.X+theme.FilmTileInset, tag.Max.Y-theme.FilmTileInset/2), theme.MinText, theme.MusicMint, label)
	}
	s.line(dst, inner, art.Max.Y+theme.FilmLabelSize+theme.FilmTileInset, theme.FilmLabelSize, row.Title, false)
	s.line(dst, inner, art.Max.Y+theme.FilmLabelSize+theme.MinText+2*theme.FilmTileInset, theme.MinText, row.Detail, true)
	return box.Intersect(dst.Bounds())
}

func (s *Screen) drawArt(dst *image.RGBA, area image.Rectangle, cover image.Image, placeholder string) {
	if cover != nil {
		if area.Size() == cover.Bounds().Size() {
			draw.Draw(dst, area, cover, cover.Bounds().Min, draw.Src)
		} else if !area.Intersect(dst.Bounds()).Empty() {
			artwork.FillClipped(dst, area, cover)
		}
		return
	}
	paint.Fill(dst, area, theme.Background)
	if placeholder != "" {
		x := (area.Min.X + area.Max.X - s.fonts.Width(theme.MinText, placeholder)) / 2
		s.line(dst, image.Rect(x, area.Min.Y, area.Max.X, area.Max.Y), (area.Min.Y+area.Max.Y+theme.MinText)/2, theme.MinText, placeholder, true)
	}
}
