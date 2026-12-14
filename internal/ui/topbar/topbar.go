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
	return drawTime(dst, fonts, fonts, theme.ClockSize, now, theme.Right, false)
}

// DrawSectionTime centers header text on the Settings button.
func DrawSectionTime(dst *image.RGBA, fonts *text.Fonts, now time.Time) image.Rectangle {
	return drawTime(dst, fonts, fonts, theme.ClockSize, now, theme.SectionHeaderRight, true)
}

// DrawCatalogTime matches the bold clock in Films and Music.
func DrawCatalogTime(dst *image.RGBA, fonts, bold *text.Fonts, now time.Time) image.Rectangle {
	return drawTime(dst, fonts, bold, theme.StatusSize, now, theme.SectionHeaderRight, true)
}

func drawTime(dst *image.RGBA, fonts, clockFont *text.Fonts, clockSize int, now time.Time, right int, section bool) image.Rectangle {
	left := right - theme.ClockWidth
	if section {
		left = theme.SectionMetadataRight - (theme.ClockWidth - theme.FilmClockWidth)
	}
	damage := image.Rect(left, theme.SafeY, right, theme.HeaderBaseline+theme.HeaderSpacing)
	paint.Fill(dst, damage, theme.Background)
	clock := now.Format(theme.ClockFormat)
	x := right - clockFont.Width(clockSize, clock)
	clockY, dateY := theme.HeaderBaseline, theme.HeaderBaseline
	date := now.Format(theme.DateFormat)
	if section {
		clockY = clockFont.CenteredBaseline(clockSize, theme.SectionHeaderCenterY, clock)
		dateY = fonts.CenteredBaseline(theme.DateSize, theme.SectionHeaderCenterY, date)
	}
	clockFont.Draw(dst, image.Pt(x, clockY), clockSize, theme.Text, clock)
	x -= theme.DateGap + fonts.Width(theme.DateSize, date)
	if section {
		x = theme.SectionMetadataRight - fonts.Width(theme.DateSize, date)
	}
	fonts.Draw(dst, image.Pt(x, dateY), theme.DateSize, theme.Secondary, date)
	return damage
}
