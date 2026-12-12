// Package topbar draws where you are and the date and time.
package topbar

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

const root = "Home"

// DrawLocation draws Home, or Home and the open section after it.
func DrawLocation(dst *image.RGBA, fonts *text.Fonts, section string) image.Rectangle {
	damage := image.Rect(theme.Left, theme.SafeY, theme.Left+theme.HeaderWidth, theme.HeaderBaseline+theme.HeaderSpacing)
	paint.Fill(dst, damage, theme.Background)
	at := image.Pt(theme.Left, theme.HeaderBaseline)
	if section == "" {
		fonts.Draw(dst, at, theme.HeaderSize, theme.Text, root)
		return damage
	}
	fonts.Draw(dst, at, theme.HeaderSize, theme.Secondary, root)
	at.X += fonts.Width(theme.HeaderSize, root)
	fonts.Draw(dst, at, theme.HeaderSize, theme.Secondary, theme.Separator)
	at.X += fonts.Width(theme.HeaderSize, theme.Separator)
	fonts.Draw(dst, at, theme.HeaderSize, theme.Text, section)
	return damage
}

// DrawTime draws the date and the time against the right edge.
func DrawTime(dst *image.RGBA, fonts *text.Fonts, now time.Time) image.Rectangle {
	return DrawTimeAt(dst, fonts, now, theme.Right)
}

func DrawTimeAt(dst *image.RGBA, fonts *text.Fonts, now time.Time, right int) image.Rectangle {
	damage := image.Rect(right-theme.ClockWidth, theme.SafeY, right, theme.HeaderBaseline+theme.HeaderSpacing)
	paint.Fill(dst, damage, theme.Background)
	clock := now.Format(theme.ClockFormat)
	x := right - fonts.Width(theme.ClockSize, clock)
	fonts.Draw(dst, image.Pt(x, theme.HeaderBaseline), theme.ClockSize, theme.Text, clock)
	date := now.Format(theme.DateFormat)
	x -= theme.DateGap + fonts.Width(theme.DateSize, date)
	fonts.Draw(dst, image.Pt(x, theme.HeaderBaseline), theme.DateSize, theme.Secondary, date)
	return damage
}
