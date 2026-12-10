package topbar

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

func Draw(dst *image.RGBA, fonts *text.Fonts, title string, now time.Time) {
	fonts.Draw(dst, image.Pt(theme.ColumnLeft+theme.MenuPadding, theme.HeaderBaseline), theme.TitleSize, theme.Text, title)
	DrawTime(dst, fonts, now)
}

func DrawTime(dst *image.RGBA, fonts *text.Fonts, now time.Time) image.Rectangle {
	right := theme.ColumnRight - theme.MenuPadding
	damage := image.Rect(right-theme.ClockWidth, theme.HeaderY, right, theme.HeaderBaseline+theme.ClockSize/3)
	paint.Fill(dst, damage, theme.Background)
	label := now.Format(theme.ClockFormat)
	fonts.Draw(dst, image.Pt(right-fonts.Width(theme.ClockSize, label), theme.HeaderBaseline), theme.ClockSize, theme.Secondary, label)
	return damage
}
