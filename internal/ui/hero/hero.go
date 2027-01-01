// Package hero draws the parts that the event page and the Games pages have in
// common: a large title, a line above it, one button and the text of a card.
package hero

import (
	"image"
	"image/color"
	"strings"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Type struct{ Regular, Bold *text.Fonts }

func New() (Type, error) {
	regular, err := text.New()
	if err != nil {
		return Type{}, err
	}
	bold, err := text.NewBold()
	return Type{regular, bold}, err
}

// Title picks the first size that shows the whole name. A name that is too long
// for all of them gets a number of lines in the last one.
func (t Type) Title(name string, sizes []theme.TitleFit, limit int) (size, lead int, lines []string) {
	for _, option := range sizes {
		size, lead = option.Size, option.Line
		lines = wrap(t.Bold, size, theme.EventTextWidth, name)
		fits := len(lines) <= option.Lines
		for _, line := range lines {
			fits = fits && t.Bold.Reach(size, line) <= theme.EventTextWidth
		}
		if fits {
			return size, lead, lines
		}
	}
	return size, lead, Wrap(t.Bold, size, theme.EventTextWidth, limit, name)
}

func (t Type) MetaWidth(label string) (width int) {
	for _, r := range label {
		width += t.Bold.Width(theme.MinText, string(r)) + theme.EventMetaTracking
	}
	return width
}

// Meta writes small capitals with some air between them.
func (t Type) Meta(dst *image.RGBA, at image.Point, ink color.RGBA, label string) {
	for _, r := range strings.ToUpper(label) {
		t.Bold.Draw(dst, at, theme.MinText, ink, string(r))
		at.X += t.Bold.Width(theme.MinText, string(r)) + theme.EventMetaTracking
	}
}

// Button gives its area, and the middle and the colour for an arrow.
func (t Type) Button(dst *image.RGBA, at image.Point, accent color.RGBA, focused bool, label string) (area image.Rectangle, arrow image.Point, ink color.RGBA) {
	width := t.Bold.Width(theme.EventLabelSize, label)
	area = image.Rect(at.X, at.Y, at.X+width+3*theme.EventActionPad+theme.EventActionIcon, at.Y+theme.EventActionHeight)
	ink = theme.EventInk
	if focused {
		paint.Rounded(dst, area, theme.EventButtonRadius, accent)
	} else {
		ink = accent
		paint.Outlined(dst, area, theme.EventButtonRadius, theme.EventCardBorder, theme.EventCardEdge, theme.EventCard)
	}
	middle := (area.Min.Y + area.Max.Y) / 2
	t.Bold.Draw(dst, image.Pt(area.Min.X+theme.EventActionPad, t.Bold.CenteredBaseline(theme.EventLabelSize, middle, "R")),
		theme.EventLabelSize, ink, label)
	return area, image.Pt(area.Max.X-theme.EventActionPad-theme.EventActionIcon/2, middle), ink
}

// Quiet is a small button with room for an icon in front. It gives its area, and
// the middle and the colour for the icon.
func (t Type) Quiet(dst *image.RGBA, at image.Point, accent color.RGBA, focused bool, label, more string) (area image.Rectangle, icon image.Point, ink color.RGBA) {
	area = t.QuietArea(at, label, more)
	first, second := theme.Text, theme.EventMuted
	if ink = accent; focused {
		first, second, ink = theme.EventInk, theme.EventInk, theme.EventInk
		paint.Rounded(dst, area, theme.GameQuietRadius, accent)
	} else {
		paint.Outlined(dst, area, theme.GameQuietRadius, 1, theme.EventCardEdge, theme.EventCard)
	}
	middle := (area.Min.Y + area.Max.Y) / 2
	baseline, left := t.Bold.CenteredBaseline(theme.EventLabelSize, middle, "R"), at.X+theme.GameQuietText
	t.Bold.Draw(dst, image.Pt(left, baseline), theme.EventLabelSize, first, label)
	if more != "" {
		t.Regular.Draw(dst, image.Pt(left+t.Bold.Width(theme.EventLabelSize, label)+theme.GameQuietGap, baseline), theme.MinText, second, more)
	}
	return area, image.Pt(at.X+theme.GameQuietPad+theme.GameQuietIcon/2, middle), ink
}

func (t Type) QuietArea(at image.Point, label, more string) image.Rectangle {
	width := theme.GameQuietText + t.Bold.Width(theme.EventLabelSize, label) + theme.GameQuietText - theme.GameQuietIcon
	if more != "" {
		width += theme.GameQuietGap + t.Regular.Width(theme.MinText, more)
	}
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(width, theme.GameQuietHeight))}
}

// CardText writes a name and its detail beside the icon of a card.
func (t Type) CardText(dst *image.RGBA, card image.Rectangle, name, detail string) {
	left, width := card.Min.X+theme.EventCardTextLeft, card.Dx()-theme.EventCardTextLeft-theme.EventCardPad
	names := Wrap(t.Bold, theme.EventLabelSize+2, width, 2, name)
	details := Wrap(t.Regular, theme.MinText, width, theme.EventCardLines-len(names), detail)
	y := (card.Min.Y+card.Max.Y)/2 - (len(names)+len(details))*theme.EventCardLine/2 + theme.MinText
	for _, line := range names {
		t.Bold.Draw(dst, image.Pt(left, y), theme.EventLabelSize+2, theme.Text, line)
		y += theme.EventCardLine
	}
	for _, line := range details {
		t.Regular.Draw(dst, image.Pt(left, y), theme.MinText, theme.EventMuted, line)
		y += theme.EventCardLine
	}
}

// Chevrons show on which side of a shelf more cards wait. They end at right.
func Chevrons(dst *image.RGBA, right, baseline int, accent color.RGBA, before, after bool) {
	y, side := baseline-theme.EventChevron, theme.EventChevron
	for _, more := range [...]struct {
		x, turn int
		shown   bool
	}{{right - 5*side, -side, before}, {right - side, side, after}} {
		ink := theme.EventCardEdge
		if more.shown {
			ink = accent
		}
		paint.Stroke(dst, image.Pt(more.x-more.turn/2, y-side), image.Pt(more.x+more.turn/2, y), theme.EventCardBorder+1, ink)
		paint.Stroke(dst, image.Pt(more.x+more.turn/2, y), image.Pt(more.x-more.turn/2, y+side), theme.EventCardBorder+1, ink)
	}
}

// Wrap keeps a number of lines and ends the last one with an ellipsis when
// something is left out. No line paints past the width.
func Wrap(fonts *text.Fonts, size, width, limit int, label string) []string {
	lines := broken(fonts, size, width, label)
	if len(lines) > limit {
		lines[limit-1] = strings.Join(lines[limit-1:], " ")
		lines = lines[:limit]
	}
	for i := range lines {
		lines[i] = Fit(fonts, size, width, lines[i])
	}
	return lines
}

// Fit shortens a line until it paints nothing past the width.
func Fit(fonts *text.Fonts, size, width int, label string) string {
	line := fonts.Fit(size, width, label)
	for room := width; ; {
		over := fonts.Reach(size, line) - width
		if over <= 0 || room <= over {
			return line
		}
		room -= over
		line = fonts.Fit(size, room, label)
	}
}

// broken is wrap with the words that are longer than a line in pieces. A piece
// fills its line, so the next one never joins it.
func broken(fonts *text.Fonts, size, width int, label string) []string {
	var words []string
	for _, word := range strings.Fields(label) {
		for fonts.Reach(size, word) > width {
			end := 0
			for at, r := range word {
				if next := at + utf8.RuneLen(r); at == 0 || fonts.Reach(size, word[:next]) <= width {
					end = next
				} else {
					break
				}
			}
			if end >= len(word) {
				break
			}
			words, word = append(words, word[:end]), word[end:]
		}
		words = append(words, word)
	}
	return wrap(fonts, size, width, strings.Join(words, " "))
}

// wrap breaks before a line that paints past the width, except in a word.
func wrap(fonts *text.Fonts, size, width int, label string) []string {
	for room := width; ; {
		lines, over := fonts.Wrap(size, room, label), 0
		for _, line := range lines {
			if strings.Contains(line, " ") {
				over = max(over, fonts.Reach(size, line)-width)
			}
		}
		if over == 0 {
			return lines
		}
		room -= over
	}
}

// FitMeta is a label in spaced capitals, cut so that it fits the width.
func (t Type) FitMeta(label string, width int) string {
	letters := []rune(strings.ToUpper(label))
	for end := len(letters); end > 0; end-- {
		short := string(letters[:end])
		if end < len(letters) {
			short += "…"
		}
		if t.MetaWidth(short) <= width {
			return short
		}
	}
	return ""
}
