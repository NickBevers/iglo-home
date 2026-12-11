package homecards

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
)

func (s *Screen) drawIcon(dst *image.RGBA, at image.Point, size int, icon brandicon.Icon) {
	s.icons.Draw(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}, icon)
}
