package musicbrowse

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
)

func (s *Screen) drawLibraryStatus(dst *image.RGBA, area image.Rectangle, message string) {
	center := area.Min.Add(area.Size().Div(2))
	center.Y -= (theme.StatusSize + theme.MusicBrowseGap) / 2
	r := theme.MusicBrowseEmptyMark / 2
	mark := image.Rect(center.X-r, center.Y-r, center.X+r, center.Y+r)
	s.icons.Draw(dst, mark, brandicon.Music)
	mask := image.NewUniform(color.Alpha{A: 255 - theme.MusicBrowseEmptyOpacity})
	draw.DrawMask(dst, mark, image.NewUniform(theme.MusicBackground), image.Point{}, mask, image.Point{}, draw.Over)
	x := center.X - s.bold.Width(theme.StatusSize, message)/2
	y := s.bold.CenteredBaseline(theme.StatusSize, center.Y+r+theme.MusicBrowseGap+theme.StatusSize/2, message)
	s.bold.Draw(dst, image.Pt(x, y), theme.StatusSize, theme.MusicText, message)
}
