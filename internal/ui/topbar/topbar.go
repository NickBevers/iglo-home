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
}

func DrawTime(dst *image.RGBA, fonts *text.Fonts, now time.Time) image.Rectangle {
	right := theme.Width - theme.SafeX
	damage := image.Rect(right-theme.ClockWidth, theme.SafeY, right, theme.SafeY+theme.ClockHeight)
	paint.Rounded(dst, damage, theme.NavigationRadius, theme.Navigation)
	label := now.Format(theme.ClockFormat)
	x := damage.Min.X + (damage.Dx()-fonts.Width(theme.ClockSize, label))/2
	y := damage.Min.Y + damage.Dy()/2 + theme.ClockSize/3
	fonts.Draw(dst, image.Pt(x, y), theme.ClockSize, theme.Text, label)
	return damage
}
