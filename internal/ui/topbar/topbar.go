package topbar

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

func Draw(dst *image.RGBA, fonts *text.Fonts, now time.Time) {
	fonts.Draw(dst, image.Pt(theme.SafeX, theme.SafeY+theme.BrandSize), theme.BrandSize, theme.Text, "Iglo Home")
	DrawTime(dst, fonts, now)
	y := theme.SafeY + theme.TopBarHeight
	paint.Fill(dst, image.Rect(theme.SafeX, y, theme.Width-theme.SafeX, y+theme.RuleWidth), theme.Border)
}

func DrawTime(dst *image.RGBA, fonts *text.Fonts, now time.Time) image.Rectangle {
	right := theme.Width - theme.SafeX
	timeWidth := fonts.Width(theme.ClockSize, "00:00")
	damage := image.Rect(right-timeWidth-theme.ClockSize, theme.SafeY, right, theme.SafeY+theme.TopBarHeight-theme.RuleWidth)
	paint.Fill(dst, damage, theme.Background)
	label := now.Format(theme.ClockFormat)
	fonts.Draw(dst, image.Pt(right-fonts.Width(theme.ClockSize, label), theme.SafeY+theme.BrandSize), theme.ClockSize, theme.Secondary, label)
	return damage
}
