package hero

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Problem writes what is wrong, and below it what to do about it, each in two
// lines at most.
func (t Type) Problem(dst *image.RGBA, y int, ink color.RGBA, headline, text string) {
	for i, line := range Wrap(t.Bold, theme.GameProblemSize, theme.EventTextWidth, 2, headline) {
		if i > 0 {
			y += theme.GameProblemLead
		}
		t.Bold.Draw(dst, image.Pt(theme.Left, y), theme.GameProblemSize, ink, line)
	}
	y += theme.GameProblemText
	for i, line := range Wrap(t.Regular, theme.GameProblemTextSize, theme.EventTextWidth, 2, text) {
		t.Regular.Draw(dst, image.Pt(theme.Left, y+i*theme.GameProblemTextLead), theme.GameProblemTextSize, theme.EventNote, line)
	}
}
