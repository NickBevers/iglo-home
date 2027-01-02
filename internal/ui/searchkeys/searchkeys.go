// Package searchkeys draws the remote controlled keyboard used in search.
package searchkeys

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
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

// Count is the number of keys.
const Count = len(keys)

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
	current := Rect(index, theme.GameKeyTop)
	x := current.Min.X + current.Dx()/2
	nearest := rowStarts[row]
	best := theme.Width
	for i := rowStarts[row]; i < rowStarts[row+1]; i++ {
		box := Rect(i, theme.GameKeyTop)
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

// FieldArea is where the typed words stand.
func FieldArea() image.Rectangle {
	return image.Rect(theme.Left, theme.GameFieldTop, theme.Left+theme.SearchWidth, theme.GameFieldTop+theme.GameFieldHeight)
}

// KeyArea is where a key lies on the search page.
func KeyArea(index int) image.Rectangle { return Rect(index, theme.GameKeyTop) }

// Rect is where a key lies on a keyboard that begins at top.
func Rect(index, top int) image.Rectangle {
	row, column := position(index)
	columns := rowStarts[row+1] - rowStarts[row]
	// Keep the last letter row aligned with the rows above it.
	if row < 3 {
		columns = 9
	}
	width := (theme.SearchWidth + theme.SearchKeyGap) / columns
	x := theme.Left + column*width
	y := top + row*(theme.SearchKeyHeight+theme.SearchKeyGap)
	if row >= 3 {
		y += theme.SearchSectionGap
	}
	return image.Rect(x, y, x+width-theme.SearchKeyGap, y+theme.SearchKeyHeight)
}

// DrawField writes the words, or the placeholder, and what was found on the right.
func DrawField(dst *image.RGBA, fonts hero.Type, query, placeholder, found string, accent color.RGBA) {
	area := FieldArea()
	paint.Outlined(dst, area, theme.GameFieldRadius, theme.GameFieldEdge, theme.EventCardEdge, theme.EventCard)
	inner, middle := area.Inset(theme.GameFieldPad), (area.Min.Y+area.Max.Y)/2
	line := func(size int) int { return fonts.Regular.CenteredBaseline(size, middle, "R") }
	if found != "" {
		inner.Max.X -= fonts.Regular.Width(theme.MinText, found)
		fonts.Regular.Draw(dst, image.Pt(inner.Max.X, line(theme.MinText)), theme.MinText, theme.EventMuted, found)
		inner.Max.X -= theme.GameFieldPad
	}
	if query == "" {
		fonts.Regular.Draw(dst, image.Pt(inner.Min.X, line(theme.GameFieldText)), theme.GameFieldText, theme.EventMuted, placeholder)
		return
	}
	// The end of a long query matters, since that is where the next letter goes.
	room := inner.Dx() - 2*theme.GameCaretWidth
	for letters := []rune(query); len(letters) > 1 && fonts.Bold.Reach(theme.GameFieldText, query) > room; {
		letters = letters[1:]
		query = "…" + string(letters)
	}
	fonts.Bold.Draw(dst, image.Pt(inner.Min.X, line(theme.GameFieldText)), theme.GameFieldText, theme.Text, query)
	x := inner.Min.X + fonts.Bold.Reach(theme.GameFieldText, query) + theme.GameCaretWidth
	top := middle - theme.GameCaretHeight/2
	paint.Fill(dst, image.Rect(x, top, x+theme.GameCaretWidth, top+theme.GameCaretHeight), accent)
}

// DrawKey draws one key of the search page over what lies behind it.
func DrawKey(dst *image.RGBA, fonts hero.Type, index int, focused bool, accent color.RGBA) image.Rectangle {
	area := KeyArea(index)
	border, edge, fill, face := 1, theme.EventCardEdge, theme.EventCard, fonts.Regular
	if focused {
		border, edge, fill, face = theme.EventCardBorder, accent, paint.Blend(theme.EventCard, accent, theme.GameKeyTint), fonts.Bold
	}
	paint.Outlined(dst, area, theme.GameTileRadius, border, edge, fill)
	label := keys[index]
	at := image.Pt((area.Min.X+area.Max.X-face.Width(theme.GameKeyText, label))/2, face.CenteredBaseline(theme.GameKeyText, (area.Min.Y+area.Max.Y)/2, "R"))
	face.Draw(dst, at, theme.GameKeyText, theme.Text, label)
	return area
}
