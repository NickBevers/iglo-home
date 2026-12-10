package dialog

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/list"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// Draw places the details of the current destination under its heading.
func Draw(dst *image.RGBA, fonts *text.Fonts, lines []string) {
	bounds := image.Rect(theme.ColumnLeft, theme.MenuY, theme.ColumnRight, theme.Height-theme.SafeY)
	list.Draw(dst, fonts, bounds, lines, -1)
}
