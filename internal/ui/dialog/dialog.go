package dialog

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/list"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// Draw places a titled panel on the current screen.
func Draw(dst *image.RGBA, fonts *text.Fonts, title string, lines []string) image.Rectangle {
	titleHeight := theme.TitleSize + theme.PanelGap
	height := 2*theme.PanelPadding + titleHeight + len(lines)*theme.ListRowHeight
	left := (theme.Width - theme.PanelWidth) / 2
	bounds := image.Rect(left, theme.PanelY, left+theme.PanelWidth, min(theme.PanelY+height, theme.Height-theme.SafeY))
	paint.Rounded(dst, bounds, theme.PanelRadius, theme.Surface)
	content := bounds.Inset(theme.PanelPadding)
	fonts.Draw(dst.SubImage(content).(*image.RGBA), content.Min.Add(image.Pt(0, theme.TitleSize)), theme.TitleSize, theme.Text, title)
	content.Min.Y += titleHeight
	content.Min.X -= theme.ListRowPadding
	list.Draw(dst, fonts, content, lines, -1)
	return bounds
}
