package filmgallery

import (
	"image"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func (s *Screen) drawCard(dst *image.RGBA, page browser.Page, layout Layout, index, first int, focused bool) image.Rectangle {
	row := page.Rows[index]
	cover := page.Thumbnails[row.ArtKey]
	if layout.Landing != nil {
		if index < layout.Landing.ResumeEnd {
			x := theme.Left + (index-first)*(theme.FilmResumeWidth+theme.FilmGap)
			box := image.Rect(x, theme.FilmResumeTop, x+theme.FilmResumeWidth, theme.FilmResumeTop+theme.FilmResumeHeight)
			return s.drawArtCard(dst, box, row, cover, theme.FilmResumeArtHeight, focused, true)
		}
		x := theme.Left + layout.Landing.compactColumn(index)*(theme.FilmResumeWidth+theme.FilmGap)
		box := image.Rect(x, theme.FilmCompactTop, x+theme.FilmResumeWidth, theme.FilmCompactTop+theme.FilmCompactHeight)
		surface(dst, box, focused)
		inner := box.Inset(theme.FilmTileInset)
		y := (box.Min.Y + box.Max.Y - theme.FilmCompactArtHeight) / 2
		art := image.Rect(inner.Min.X, y, inner.Min.X+theme.FilmCompactArtWidth, y+theme.FilmCompactArtHeight)
		s.drawContainedArt(dst, art, cover)
		inner.Min.X = art.Max.X + theme.FilmTileInset
		s.line(dst, inner, box.Min.Y+theme.FilmCompactHeight/2-2, theme.MinText, row.Title, false)
		s.line(dst, inner, box.Min.Y+theme.FilmCompactHeight/2+theme.MinText+4, theme.MinText, row.Detail, true)
		return box
	}
	if layout.Results != nil {
		return s.drawListCard(dst, resultBox(layout.Results, index, first), row, cover, focused, true)
	}
	columns, height, artHeight := layout.Columns(), layout.cardHeight(), theme.FilmPosterHeight
	if layout.Cards == Landscape {
		artHeight = theme.FilmResumeArtHeight
	}
	width := (theme.Right - theme.Left - (columns-1)*theme.FilmGap) / columns
	visible := index - first
	col, gridRow := visible%columns, visible/columns
	x := theme.Left + col*(width+theme.FilmGap)
	y := theme.FilmGridTop + theme.MinText + gridRow*(height+theme.FilmGap)
	box := image.Rect(x, y, x+width, y+height)
	viewport := dst.SubImage(image.Rect(theme.Left, theme.FilmGridTop, theme.Right, theme.FilmGridBottom)).(*image.RGBA)
	if layout.Cards == Rows {
		return s.drawListCard(viewport, box, row, cover, focused, false)
	}
	return s.drawArtCard(viewport, box, row, cover, artHeight, focused, layout.Cards == Landscape).Intersect(viewport.Bounds())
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
