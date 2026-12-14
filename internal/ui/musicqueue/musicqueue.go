// Package musicqueue draws compact controls above the Music queue.
package musicqueue

import (
	"image"
	"image/color"
	"image/draw"
	"strconv"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Info struct {
	Shuffle, Repeat, RepeatOne bool
	Current, Count             int
	Playing, Actions, Opening  bool
	Artist                     string
}

// Shade darkens the uncovered part of the parent frame once when the drawer opens.
func Shade(dst *image.RGBA) {
	area := dst.Bounds()
	area.Max.Y = theme.MusicQueueTop
	draw.Draw(dst, area, image.NewUniform(color.RGBA{A: theme.MusicQueueScrim}), image.Point{}, draw.Over)
}

func Panel(dst *image.RGBA) image.Rectangle {
	panel := dst.Bounds()
	panel.Min.Y = theme.MusicQueueTop
	paint.Fill(dst, panel, theme.MusicBackground)
	paint.Fill(dst, image.Rect(panel.Min.X, panel.Min.Y, panel.Max.X, panel.Min.Y+theme.HintCapBorder), theme.MusicRangeTrack)
	return panel
}

func Draw(dst *image.RGBA, info Info, focus int, regular, bold *text.Fonts) image.Rectangle {
	right := theme.MusicQueueControlsRight
	top := theme.MusicQueueHeaderTop
	area := image.Rect(theme.Left, top, right, top+theme.MusicQueueHeading)
	paint.Fill(dst, area, theme.MusicBackground)
	shuffle := button(right-2*theme.MusicQueueControl-theme.MusicQueueGap, top)
	repeat := button(right-theme.MusicQueueControl, top)

	count := strconv.Itoa(info.Count) + " tracks"
	if info.Count == 1 {
		count = "1 track"
	}
	if focus == 0 {
		count = "Shuffle off"
		if info.Shuffle {
			count = "Shuffle on"
		}
	}
	if focus == 1 {
		count = "Repeat off"
		if info.RepeatOne {
			count = "Repeat one"
		} else if info.Repeat {
			count = "Repeat all"
		}
	}
	centerY := top + theme.MusicQueueControl/2
	countX := shuffle.Min.X - theme.MusicQueueGap - regular.Width(theme.MinText, count)
	regular.Draw(dst, image.Pt(countX, regular.CenteredBaseline(theme.MinText, centerY, count)), theme.MinText, theme.MusicMuted, count)
	bold.Draw(dst, image.Pt(area.Min.X, bold.CenteredBaseline(theme.HeaderSize, centerY, "Queue")), theme.HeaderSize, theme.MusicText, "Queue")
	DrawShuffle(dst, shuffle.Min.Add(shuffle.Size().Div(2)), control(dst, shuffle, focus == 0, info.Shuffle), theme.MusicQueueGlyph, theme.MusicQueueStroke)
	repeatIcon(dst, repeat.Min.Add(repeat.Size().Div(2)), control(dst, repeat, focus == 1, info.Repeat), info.RepeatOne)

	return area
}

func button(x, y int) image.Rectangle {
	return image.Rect(x, y, x+theme.MusicQueueControl, y+theme.MusicQueueControl)
}

func control(dst *image.RGBA, box image.Rectangle, focus, on bool) color.RGBA {
	background, outline, ink, border := theme.MusicSurface, theme.DashboardBorder, theme.MusicText, theme.HintCapBorder
	if on {
		background, outline, ink = theme.MusicMint, theme.MusicMint, theme.MusicOnMint
	}
	if focus {
		outline, border = theme.Focus, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.MusicQueueControl/2, border, outline, background)
	return ink
}

func DrawShuffle(dst *image.RGBA, center image.Point, ink color.RGBA, radius, stroke int) {
	r, offset, tip := radius, radius/3, stroke+1
	top, bottom := -r+offset, r-offset
	path(dst, center, ink, stroke, image.Pt(-r, top), image.Pt(-r/2, top), image.Pt(r/2, bottom), image.Pt(r, bottom))
	path(dst, center, ink, stroke, image.Pt(-r, bottom), image.Pt(-r/2, bottom), image.Pt(r/2, top), image.Pt(r, top))
	for _, y := range []int{top, bottom} {
		path(dst, center, ink, stroke, image.Pt(r-tip, y-tip), image.Pt(r, y), image.Pt(r-tip, y+tip))
	}
}

func repeatIcon(dst *image.RGBA, center image.Point, ink color.RGBA, one bool) {
	r := theme.MusicQueueGlyph
	path(dst, center, ink, theme.MusicQueueStroke, image.Pt(-r, -2), image.Pt(-r, -r+4), image.Pt(r, -r+4), image.Pt(r-5, -r-1))
	path(dst, center, ink, theme.MusicQueueStroke, image.Pt(r, -r+4), image.Pt(r-5, -r+9))
	path(dst, center, ink, theme.MusicQueueStroke, image.Pt(r, 2), image.Pt(r, r-4), image.Pt(-r, r-4), image.Pt(-r+5, r+1))
	path(dst, center, ink, theme.MusicQueueStroke, image.Pt(-r, r-4), image.Pt(-r+5, r-9))
	if one {
		path(dst, center, ink, theme.MusicQueueStroke, image.Pt(-3, -2), image.Pt(1, -5), image.Pt(1, 5))
	}
}

func path(dst *image.RGBA, center image.Point, ink color.RGBA, stroke int, points ...image.Point) {
	for i := 1; i < len(points); i++ {
		paint.Stroke(dst, center.Add(points[i-1]), center.Add(points[i]), stroke, ink)
	}
}
