// Package hints draws the remote keys that do something on the current screen.
package hints

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// Hint names a key on the remote and what it does here.
type Hint struct {
	Key    string
	Action string
}

// Bounds is the strip along the bottom edge that Draw paints.
func Bounds() image.Rectangle {
	return image.Rect(theme.Left, theme.HintTop, theme.Right, theme.Bottom)
}

// Draw replaces the strip with the given hints, from left to right.
func Draw(dst *image.RGBA, fonts *text.Fonts, hints []Hint) image.Rectangle {
	return DrawOn(dst, fonts, theme.Background, hints)
}

// DrawOn is Draw for a screen with a background of its own.
func DrawOn(dst *image.RGBA, fonts *text.Fonts, background color.RGBA, hints []Hint) image.Rectangle {
	damage := Bounds()
	paint.Fill(dst, damage, background)
	x := theme.Left
	baseline := theme.HintTop + theme.HintBaseline
	for _, hint := range hints {
		width := fonts.Width(theme.HintSize, hint.Key) + 2*theme.HintCapPadding
		key := image.Rect(x, theme.HintTop, x+width, theme.Bottom)
		paint.Outlined(dst, key, theme.HintCapRadius, theme.HintCapBorder, theme.KeyBorder, background)
		fonts.Draw(dst, image.Pt(x+theme.HintCapPadding, baseline), theme.HintSize, theme.Text, hint.Key)
		x = key.Max.X + theme.HintLabelGap
		fonts.Draw(dst, image.Pt(x, baseline), theme.HintSize, theme.Secondary, hint.Action)
		x += fonts.Width(theme.HintSize, hint.Action) + theme.HintGap
	}
	return damage
}

// Header are the hints while a button of the header has the keys. Below leads
// back to the page.
func Header(atSettings, settings bool, below, back Hint) []Hint {
	switch {
	case atSettings:
		return []Hint{{Key: "OK", Action: "Settings"}, {Key: "Right", Action: "Home"}, below, back}
	case settings:
		return []Hint{{Key: "OK", Action: "Home"}, {Key: "Left", Action: "Settings"}, below, back}
	}
	return []Hint{{Key: "OK", Action: "Home"}, below, back}
}
