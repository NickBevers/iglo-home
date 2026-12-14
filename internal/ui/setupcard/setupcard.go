// Package setupcard draws setup guidance for unconfigured services.
package setupcard

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type State struct {
	Icon   brandicon.Icon
	Title  string
	Detail string
	Next   string
}

func Draw(dst *image.RGBA, fonts *text.Fonts, icons *brandicon.Set, state State) {
	center := dst.Bounds().Min.Add(dst.Bounds().Size().Div(2))
	size := image.Pt(theme.SetupCardWidth, theme.SetupCardHeight)
	box := image.Rectangle{Min: center.Sub(size.Div(2))}
	box.Max = box.Min.Add(size)
	paint.Outlined(dst, box, theme.RowRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)

	iconTop := box.Min.Y + theme.SetupCardIconTop
	iconLeft := center.X - theme.SetupCardIconSize/2
	icons.Draw(dst, image.Rect(iconLeft, iconTop, iconLeft+theme.SetupCardIconSize, iconTop+theme.SetupCardIconSize), state.Icon)
	centered := func(offset, size int, label string) image.Point {
		y := box.Min.Y + offset
		return image.Pt(center.X-fonts.Width(size, label)/2, fonts.CenteredBaseline(size, y, label))
	}
	fonts.Draw(dst, centered(theme.SetupCardTitleY, theme.HeaderSize, state.Title), theme.HeaderSize, theme.Text, state.Title)
	fonts.Draw(dst, centered(theme.SetupCardDetailY, theme.MinText, state.Detail), theme.MinText, theme.Secondary, state.Detail)
	fonts.Draw(dst, centered(theme.SetupCardNextY, theme.MinText, state.Next), theme.MinText, theme.Secondary, state.Next)
}
