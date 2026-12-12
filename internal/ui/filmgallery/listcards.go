package filmgallery

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func (s *Screen) drawListCard(dst *image.RGBA, box image.Rectangle, row browser.Row, cover image.Image, focused bool) image.Rectangle {
	surface(dst, box, focused)
	inner := box.Inset(theme.FilmTileInset)
	if row.ArtKey != "" || row.Kind == "Episode" {
		width := theme.FilmListThumbWidth
		if row.Kind != "Episode" && !row.Wide {
			width = inner.Dy() * 2 / 3
		}
		art := image.Rect(inner.Min.X, inner.Min.Y, inner.Min.X+width, inner.Max.Y)
		s.drawContainedArt(dst, art, cover)
		s.drawProgress(dst, art, row.Progress)
		inner.Min.X = art.Max.X + theme.FilmTileInset
	}
	middle := (inner.Min.Y + inner.Max.Y) / 2
	s.line(dst, inner, middle-theme.FilmLabelSize/2, theme.MinText, row.Kind, true)
	s.line(dst, inner, middle+theme.MinText/2, theme.FilmLabelSize, row.Title, false)
	s.line(dst, inner, middle+theme.FilmLabelSize+theme.FilmTileInset, theme.MinText, row.Detail, true)
	return box
}

func (s *Screen) drawContainedArt(dst *image.RGBA, area image.Rectangle, cover image.Image) {
	paint.Fill(dst, area, theme.Background)
	if cover != nil {
		size := cover.Bounds().Size()
		width, height := area.Dx(), area.Dx()*size.Y/size.X
		if height > area.Dy() {
			width, height = area.Dy()*size.X/size.Y, area.Dy()
		}
		width, height = max(1, width), max(1, height)
		origin := image.Pt(area.Min.X+(area.Dx()-width)/2, area.Min.Y+(area.Dy()-height)/2)
		artwork.FillClipped(dst, image.Rectangle{Min: origin, Max: origin.Add(image.Pt(width, height))}, cover)
	}
}

func (s *Screen) drawProgress(dst *image.RGBA, art image.Rectangle, progress float64) {
	if progress <= 0 {
		return
	}
	bar := image.Rect(art.Min.X, art.Max.Y-theme.FilmProgressHeight, art.Max.X, art.Max.Y)
	paint.Fill(dst, bar, theme.DashboardTrack)
	bar.Max.X = bar.Min.X + int(float64(bar.Dx())*progress)
	paint.Fill(dst, bar, theme.Focus)
}
