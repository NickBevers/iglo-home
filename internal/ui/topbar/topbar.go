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
	if section == "" {
		WriteLocation(dst, fonts)
	} else {
		WriteLocation(dst, fonts, section)
	}
	return damage
}

// WriteLocation draws Home and the open pages over whatever is there.
func WriteLocation(dst *image.RGBA, fonts *text.Fonts, pages ...string) {
	at, label := image.Pt(theme.Left, theme.HeaderBaseline), root
	for _, page := range pages {
		fonts.Draw(dst, at, theme.HeaderSize, theme.Secondary, label)
		at.X += fonts.Width(theme.HeaderSize, label)
		fonts.Draw(dst, at, theme.HeaderSize, theme.Secondary, theme.Separator)
		at.X += fonts.Width(theme.HeaderSize, theme.Separator)
		label = page
	}
	fonts.Draw(dst, at, theme.HeaderSize, theme.Text, label)
}

// LocationWidth is the room that WriteLocation takes before its last page.
func LocationWidth(fonts *text.Fonts, pages ...string) (width int) {
	for _, page := range append([]string{root}, pages...) {
		width += fonts.Width(theme.HeaderSize, page) + fonts.Width(theme.HeaderSize, theme.Separator)
	}
	return width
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

// SectionTimeBounds is what DrawSectionTime paints.
func SectionTimeBounds() image.Rectangle {
	return timeBounds(theme.SectionHeaderRight, true)
}

// WriteSectionTime is DrawSectionTime over whatever is there.
func WriteSectionTime(dst *image.RGBA, fonts *text.Fonts, now time.Time) {
	writeTime(dst, fonts, fonts, theme.ClockSize, now, theme.SectionHeaderRight, true)
}

// ClockBounds is what WriteClock paints.
func ClockBounds() image.Rectangle {
	return image.Rect(theme.SectionHeaderRight-theme.SectionClockSlot-theme.SectionClockReach, theme.SafeY, theme.SectionHeaderRight, theme.HeaderBaseline+theme.HeaderSpacing)
}

// WriteClock is WriteSectionTime without the date, where Search has its place.
func WriteClock(dst *image.RGBA, fonts *text.Fonts, now time.Time) {
	clock := now.Format(theme.ClockFormat)
	at := image.Pt(theme.SectionHeaderRight-fonts.Width(theme.ClockSize, clock), fonts.CenteredBaseline(theme.ClockSize, theme.SectionHeaderCenterY, clock))
	fonts.Draw(dst, at, theme.ClockSize, theme.Text, clock)
}

func timeBounds(right int, section bool) image.Rectangle {
	left := right - theme.ClockWidth
	if section {
		left = theme.SectionMetadataRight - (theme.ClockWidth - theme.FilmClockWidth)
	}
	return image.Rect(left, theme.SafeY, right, theme.HeaderBaseline+theme.HeaderSpacing)
}

func drawTime(dst *image.RGBA, fonts, clockFont *text.Fonts, clockSize int, now time.Time, right int, section bool) image.Rectangle {
	damage := timeBounds(right, section)
	paint.Fill(dst, damage, theme.Background)
	writeTime(dst, fonts, clockFont, clockSize, now, right, section)
	return damage
}

func writeTime(dst *image.RGBA, fonts, clockFont *text.Fonts, clockSize int, now time.Time, right int, section bool) {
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
}
