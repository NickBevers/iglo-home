// Package list paints the rows that the focus moves through.
package list

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Look is how a row shows its place in the focus.
type Look int

const (
	// Plain is a row that is neither focused nor current.
	Plain Look = iota
	// Selected is the current row of a list while the focus is elsewhere.
	Selected
	// Focused is the row the next OK acts on.
	Focused
)

// Row paints the background of a row and returns the colour for its label.
func Row(dst *image.RGBA, rect image.Rectangle, look Look) color.RGBA {
	paint.Fill(dst, rect, theme.Background)
	switch look {
	case Focused:
		paint.Outlined(dst, rect, theme.RowRadius, theme.FocusRing, theme.Focus, theme.FocusSurface)
		return theme.Text
	case Selected:
		paint.Rounded(dst, rect, theme.RowRadius, theme.SelectedSurface)
		top := rect.Min.Y + (rect.Dy()-theme.MarkerHeight)/2
		left := rect.Min.X + theme.MarkerInset
		marker := image.Rect(left, top, left+theme.MarkerWidth, top+theme.MarkerHeight)
		paint.Rounded(dst, marker, theme.MarkerWidth/2, theme.Focus)
		return theme.Text
	}
	return theme.Secondary
}
