package filmdetail

import (
	"image"
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

func drawActionIcon(dst *image.RGBA, center image.Point, kind ActionKind, ink color.RGBA) {
	radius := theme.FilmDetailIconSize / 2
	stroke := theme.FilmDetailIconStroke
	switch kind {
	case Restart:
		point := func(degrees int) image.Point {
			angle := float64(degrees) * math.Pi / 180
			return center.Add(image.Pt(int(math.Round(float64(radius)*math.Cos(angle))), int(math.Round(float64(radius)*math.Sin(angle)))))
		}
		last := point(220)
		for angle := 230; angle <= 530; angle += 10 {
			next := point(angle)
			paint.Stroke(dst, last, next, stroke, ink)
			last = next
		}
		tip := point(220)
		paint.Stroke(dst, tip, tip.Add(image.Pt(0, -radius/2)), stroke, ink)
		paint.Stroke(dst, tip, tip.Add(image.Pt(radius/2, 0)), stroke, ink)
	default:
		if kind == NextEpisode {
			paint.Fill(dst, image.Rect(center.X+radius-stroke, center.Y-radius, center.X+radius, center.Y+radius), ink)
			center.X -= stroke
			radius -= stroke
		}
		for y := -radius; y <= radius; y++ {
			width := 2 * (radius - max(y, -y))
			paint.Fill(dst, image.Rect(center.X-radius, center.Y+y, center.X-radius+width+1, center.Y+y+1), ink)
		}
	}
}

// DrawPlaybackAction draws a single line inside the button and shares the
// primary, secondary and focused styles across film and series details.
func DrawPlaybackAction(dst *image.RGBA, fonts *text.Fonts, box image.Rectangle, action Action, primary, focused bool) {
	radius := box.Dy() / 2
	border, fill, ink, width := theme.DashboardBorder, theme.SelectedSurface, theme.Text, theme.HintCapBorder
	if primary {
		border, fill, ink = theme.Focus, theme.Focus, theme.Background
	} else if focused {
		border, fill = theme.Focus, theme.FocusSurface
	}
	if focused {
		paint.Outlined(dst, box, radius, theme.FocusRing, theme.Text, theme.Background)
		box = box.Inset(theme.FocusRing * 2)
		radius = box.Dy() / 2
	}
	paint.Outlined(dst, box, radius, width, border, fill)
	inner := box
	inner.Min.X += theme.FilmDetailActionInset
	inner.Max.X -= theme.FilmDetailActionInset
	middle := box.Min.Y + box.Dy()/2
	group := theme.FilmDetailIconSize + theme.FilmDetailIconGap + fonts.Width(theme.MinText, action.Label)
	inner.Min.X += max(0, (inner.Dx()-group)/2)
	symbol := image.Pt(inner.Min.X+theme.FilmDetailIconSize/2, middle)
	drawActionIcon(dst, symbol, action.Kind, ink)
	inner.Min.X += theme.FilmDetailIconSize + theme.FilmDetailIconGap
	line(fonts, dst, inner, fonts.CenteredBaseline(theme.MinText, middle, action.Label), theme.MinText, ink, action.Label)
}
