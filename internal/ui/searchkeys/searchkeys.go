// Package searchkeys draws the remote controlled keyboard used in search.
package searchkeys

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/list"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

const Columns = 8

var keys = [...]string{
	"A", "B", "C", "D", "E", "F", "G", "H",
	"I", "J", "K", "L", "M", "N", "O", "P",
	"Q", "R", "S", "T", "U", "V", "W", "X",
	"Y", "Z", "0", "1", "2", "3", "4", "5",
	"6", "7", "8", "9", "Space", "Delete", "Search",
}

const Submit = len(keys) - 1

func Key(index int) string { return keys[index] }

func Draw(dst *image.RGBA, fonts *text.Fonts, focus int) {
	for index := range keys {
		drawKey(dst, fonts, index, index == focus)
	}
}

func DrawFocus(dst *image.RGBA, fonts *text.Fonts, before, after int) []image.Rectangle {
	if before == after {
		return nil
	}
	return []image.Rectangle{drawKey(dst, fonts, before, false), drawKey(dst, fonts, after, true)}
}

func drawKey(dst *image.RGBA, fonts *text.Fonts, index int, focused bool) image.Rectangle {
	x := theme.Left + index%Columns*theme.SearchKeyWidth
	y := theme.BrowserRowsY + index/Columns*theme.SearchKeyHeight
	bounds := image.Rect(x, y, x+theme.SearchKeyWidth-theme.SearchKeyGap, y+theme.SearchKeyHeight-theme.SearchKeyGap)
	style := list.Plain
	if focused {
		style = list.Focused
	}
	ink := list.Row(dst, bounds, style)
	key := keys[index]
	start := image.Pt(x+(bounds.Dx()-fonts.Width(theme.MinText, key))/2, y+theme.SearchKeyBaseline)
	fonts.Draw(dst, start, theme.MinText, ink, key)
	return bounds
}
