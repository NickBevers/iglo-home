package filmgallery

import (
	"image"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func (s *Screen) drawListCard(dst *image.RGBA, box image.Rectangle, row browser.Row, cover image.Image, focused, result bool) image.Rectangle {
	surface(dst, box, focused)
	inner := box.Inset(theme.FilmTileInset)
	if row.ArtKey != "" || row.Kind == "Episode" {
		height := inner.Dy()
		width := theme.FilmListThumbWidth
		if result {
			height = min(height, theme.FilmResultThumbHeight)
			if row.Kind == "Episode" || row.Wide {
				height = width * 9 / 16
			}
		}
		if row.Kind != "Episode" && !row.Wide {
			width = height * 2 / 3
		}
		y := (inner.Min.Y + inner.Max.Y - height) / 2
		art := image.Rect(inner.Min.X, y, inner.Min.X+width, y+height)
		s.drawContainedArt(dst, art, cover)
		s.drawProgress(dst, art, row.Progress)
		inner.Min.X = art.Max.X + theme.FilmTileInset
	}
	middle := (inner.Min.Y + inner.Max.Y) / 2
	tag := inner
	detail := row.Detail
	if result && row.Watched {
		badge := "Watched"
		width := s.bold.Width(theme.MinText, badge)
		at := image.Pt(inner.Max.X-width-theme.FilmTileInset, middle-theme.FilmLabelSize/2)
		s.bold.Draw(dst, at, theme.MinText, theme.Ready, badge)
		icon := at.Sub(image.Pt(theme.FilmTileInset, theme.FilmTileInset))
		tip := icon.Add(image.Pt(-theme.FilmTileInset/3, theme.FilmTileInset/3))
		paint.Stroke(dst, tip.Sub(image.Pt(theme.FilmTileInset/2, theme.FilmTileInset/2)), tip, theme.FilmDetailIconStroke, theme.Ready)
		paint.Stroke(dst, tip, tip.Add(image.Pt(theme.FilmTileInset, -theme.FilmTileInset)), theme.FilmDetailIconStroke, theme.Ready)
		tag.Max.X = icon.X - theme.FilmTileInset
		detail = strings.TrimSuffix(detail, " · Watched")
		if detail == "Watched" {
			detail = ""
		}
	}
	s.line(dst, tag, middle-theme.FilmLabelSize/2, theme.MinText, row.Kind, true)
	if result {
		title := row.Title
		if s.bold.Width(theme.FilmLabelSize, title) <= inner.Dx() {
			s.bold.Draw(dst.SubImage(inner).(*image.RGBA), image.Pt(inner.Min.X, middle+theme.MinText/2), theme.FilmLabelSize, theme.Text, title)
		} else {
			s.line(dst, inner, middle+theme.MinText/2, theme.FilmLabelSize, title, false)
		}
	} else {
		s.line(dst, inner, middle+theme.MinText/2, theme.FilmLabelSize, row.Title, false)
	}
	s.line(dst, inner, middle+theme.FilmLabelSize+theme.FilmTileInset, theme.MinText, detail, true)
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
