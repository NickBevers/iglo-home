package homecards

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func drawIcon(dst *image.RGBA, at image.Point, kind int, ink color.RGBA) {
	line := func(x1, y1, x2, y2 int) {
		paint.Stroke(dst, at.Add(image.Pt(x1, y1)), at.Add(image.Pt(x2, y2)), theme.DashboardIconStroke, ink)
	}
	dot := func(x, y int) {
		paint.Rounded(dst, image.Rect(x-4, y-4, x+5, y+5).Add(at), 4, ink)
	}
	switch kind {
	case home.Films:
		line(3, 10, 29, 10)
		line(3, 10, 3, 26)
		line(29, 10, 29, 26)
		line(3, 26, 29, 26)
		for x := 3; x <= 23; x += 10 {
			line(x, 4, x+5, 10)
		}
	case home.Music:
		line(12, 6, 12, 24)
		line(27, 3, 27, 19)
		line(12, 6, 27, 3)
		dot(9, 25)
		dot(24, 20)
	case home.Games:
		line(7, 9, 25, 9)
		line(7, 9, 2, 22)
		line(2, 22, 6, 24)
		line(6, 24, 12, 19)
		line(12, 19, 20, 19)
		line(20, 19, 26, 24)
		line(26, 24, 30, 22)
		line(30, 22, 25, 9)
		line(8, 14, 14, 14)
		line(11, 11, 11, 17)
		line(20, 14, 21, 14)
		line(24, 16, 25, 16)
	case home.Settings:
		line(3, 7, 29, 7)
		line(3, 16, 29, 16)
		line(3, 25, 29, 25)
		dot(10, 7)
		dot(22, 16)
		dot(13, 25)
	}
}
