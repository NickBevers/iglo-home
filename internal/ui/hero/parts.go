package hero

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Heading names a shelf or a group. Its baseline is at.
func (t Type) Heading(dst *image.RGBA, at image.Point, label string) {
	t.Bold.Draw(dst, at, theme.BrowserLabelSize, theme.Text, label)
}

// Progress fills bar as far as a title was watched. It has one colour and a dark
// edge, so that it reads on any picture.
func Progress(dst *image.RGBA, bar image.Rectangle, part float64) {
	back := bar.Inset(-theme.FilmBarBack)
	paint.Rounded(dst, back, back.Dy()/2, theme.EventInk)
	paint.Rounded(dst, bar, bar.Dy()/2, theme.EventBarTrack)
	bar.Max.X = bar.Min.X + max(bar.Dy(), int(float64(bar.Dx())*max(0, min(1, part))))
	paint.Rounded(dst, bar, bar.Dy()/2, theme.FilmProgressInk)
}

// Watched is the mark of a title that was seen.
func Watched(dst *image.RGBA, middle image.Point) {
	half := theme.FilmBadge / 2
	paint.Rounded(dst, image.Rect(middle.X-half, middle.Y-half, middle.X+half, middle.Y+half), half, theme.EventInk)
	tip := middle.Add(image.Pt(-half/6, half/3))
	paint.Stroke(dst, tip.Sub(image.Pt(half/3, half/3)), tip, theme.FilmBadgeStroke, theme.Ready)
	paint.Stroke(dst, tip, tip.Add(image.Pt(half*3/5, -half*3/5)), theme.FilmBadgeStroke, theme.Ready)
}

// ring goes around something with corners of this radius.
func ring(dst *image.RGBA, area image.Rectangle, radius int, edge color.RGBA, width int) {
	reach := theme.GameRingGap + width
	paint.Outlined(dst, area.Inset(-reach), radius+reach, width, edge, theme.EventInk)
}
