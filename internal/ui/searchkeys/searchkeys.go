// Package searchkeys draws the remote controlled keyboard used in search.
package searchkeys

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

var keys = [...]string{
	"A", "B", "C", "D", "E", "F", "G", "H", "I",
	"J", "K", "L", "M", "N", "O", "P", "Q", "R",
	"S", "T", "U", "V", "W", "X", "Y", "Z",
	"1", "2", "3", "4", "5", "6", "7", "8", "9", "0",
	"Space", "Delete", "Search",
}

// Row starts share the same width so vertical focus follows the closest key.
var rowStarts = [...]int{0, 9, 18, 26, 36, len(keys)}

const Submit = len(keys) - 1

func Key(index int) string { return keys[index] }

func Move(index int, kind input.Kind) int {
	row, column := position(index)
	switch kind {
	case input.Left:
		if column > 0 {
			return index - 1
		}
	case input.Right:
		if index+1 < rowStarts[row+1] {
			return index + 1
		}
	case input.Up:
		if row > 0 {
			return closest(index, row-1)
		}
	case input.Down:
		if row+2 < len(rowStarts) {
			return closest(index, row+1)
		}
	}
	return index
}

func closest(index, row int) int {
	current := keyRect(index)
	x := current.Min.X + current.Dx()/2
	nearest := rowStarts[row]
	best := theme.Width
	for i := rowStarts[row]; i < rowStarts[row+1]; i++ {
		box := keyRect(i)
		delta := x - (box.Min.X + box.Dx()/2)
		if distance := max(delta, -delta); distance < best {
			nearest, best = i, distance
		}
	}
	return nearest
}

func position(index int) (row, column int) {
	for rowStarts[row+1] <= index {
		row++
	}
	return row, index - rowStarts[row]
}

func Draw(dst *image.RGBA, fonts *text.Fonts, focus int) {
	for index := range keys {
		drawKey(dst, fonts, index, index == focus)
	}
}

func DrawQuery(dst *image.RGBA, fonts *text.Fonts, query string) image.Rectangle {
	box := image.Rect(theme.Left, theme.SearchFieldTop, theme.Left+theme.SearchWidth, theme.SearchFieldTop+theme.SearchKeyHeight)
	paint.Outlined(dst, box, theme.RowRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)
	ink := theme.Text
	if query == "" {
		query, ink = "Search titles", theme.Secondary
	}
	inner := box.Inset(theme.FilmTileInset)
	for fonts.Width(theme.BrowserLabelSize, query) > inner.Dx() {
		characters := []rune(query)
		query = "…" + string(characters[2:])
	}
	fonts.Draw(dst.SubImage(inner).(*image.RGBA), image.Pt(inner.Min.X, fonts.CenteredBaseline(theme.BrowserLabelSize, (box.Min.Y+box.Max.Y)/2, "Search titles")), theme.BrowserLabelSize, ink, query)
	return box
}

func DrawFocus(dst *image.RGBA, fonts *text.Fonts, before, after int) []image.Rectangle {
	if before == after {
		return nil
	}
	return []image.Rectangle{drawKey(dst, fonts, before, false), drawKey(dst, fonts, after, true)}
}

func keyRect(index int) image.Rectangle {
	row, column := position(index)
	columns := rowStarts[row+1] - rowStarts[row]
	// Keep the last letter row aligned with the rows above it.
	if row < 3 {
		columns = 9
	}
	width := (theme.SearchWidth + theme.SearchKeyGap) / columns
	x := theme.Left + column*width
	y := theme.SearchKeyTop + row*(theme.SearchKeyHeight+theme.SearchKeyGap)
	if row >= 3 {
		y += theme.SearchSectionGap
	}
	return image.Rect(x, y, x+width-theme.SearchKeyGap, y+theme.SearchKeyHeight)
}

func drawKey(dst *image.RGBA, fonts *text.Fonts, index int, focused bool) image.Rectangle {
	bounds := keyRect(index)
	paint.Fill(dst, bounds, theme.Background)
	border, fill, width := theme.DashboardBorder, theme.SelectedSurface, theme.HintCapBorder
	if focused {
		border, fill, width = theme.Focus, theme.FocusSurface, theme.FocusRing
	}
	paint.Outlined(dst, bounds, theme.RowRadius, width, border, fill)
	key := keys[index]
	start := image.Pt(bounds.Min.X+(bounds.Dx()-fonts.Width(theme.MinText, key))/2,
		fonts.CenteredBaseline(theme.MinText, (bounds.Min.Y+bounds.Max.Y)/2, key))
	fonts.Draw(dst, start, theme.MinText, theme.Text, key)
	return bounds
}
