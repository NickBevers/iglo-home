// Package dialog lays out the questions over the event page and the page of a
// game: text in blocks from top to bottom, and buttons that end at the right.
package dialog

import (
	"image"
	"image/color"
	"sort"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Block is one part of a dialog, from top to bottom.
type Block struct {
	Height int
	Draw   func(dst *image.RGBA, area image.Rectangle)
}

// Layout is a dialog that is ready to draw.
type Layout struct {
	Box     image.Rectangle
	Blocks  []Block
	Fits    bool
	buttons bool
}

// Plan takes the first size that shows the whole text. Only when none does
// it cuts words anywhere, to use every line in full.
func Plan(fonts hero.Type, accent color.RGBA, buttons bool, write func(*Writer)) (result Layout) {
	result.buttons = buttons
	for _, tight := range [...]bool{false, true} {
		for i, size := range theme.EventDialogLayouts {
			if tight && i < len(theme.EventDialogLayouts)-1 {
				continue
			}
			w := Writer{fonts: fonts, accent: accent, width: size.Width - 2*theme.EventDialogPad, size: size.Text, line: size.Line, tight: tight}
			write(&w)
			result.Blocks = w.blocks
			height := 2 * theme.EventDialogPad
			if buttons {
				height += 2*theme.EventDialogGap + theme.EventDialogButtonH
			}
			for _, b := range result.Blocks {
				height += b.Height
			}
			room := theme.Height - 2*theme.SafeY
			result.Fits = height <= room
			height = min(height, room)
			left, top := (theme.Width-size.Width)/2, (theme.Height-height)/2
			result.Box = image.Rect(left, top, left+size.Width, top+height)
			if result.Fits {
				return result
			}
		}
	}
	return result
}

// Draw paints the box and its text. The buttons come from Buttons.
func (l Layout) Draw(dst *image.RGBA) {
	paint.Outlined(dst, l.Box, theme.EventDialogRadius, theme.EventDialogBorder, theme.EventDialogEdge, theme.EventDialog)
	body := l.Box.Inset(theme.EventDialogPad)
	if l.buttons {
		body.Max.Y -= theme.EventDialogButtonH + theme.EventDialogGap
	}
	clipped := dst.SubImage(body).(*image.RGBA)
	y := body.Min.Y
	for _, b := range l.Blocks {
		if b.Draw != nil {
			b.Draw(clipped, image.Rect(body.Min.X, y, body.Max.X, y+b.Height))
		}
		y += b.Height
	}
}

// Writer collects the blocks for one size of the dialog.
type Writer struct {
	fonts             hero.Type
	accent            color.RGBA
	width, size, line int
	tight             bool
	blocks            []Block
}

func (w *Writer) Add(blocks ...Block) { w.blocks = append(w.blocks, blocks...) }

func (w *Writer) Gap(height int) { w.Add(Block{Height: height}) }

// Meta says in small capitals what the dialog is about.
func (w *Writer) Meta(label string) {
	for _, line := range Break(w.fonts.MetaWidth, w.width, strings.ToUpper(label), w.tight) {
		w.Add(Block{theme.EventDialogMetaH, func(dst *image.RGBA, area image.Rectangle) {
			w.fonts.Meta(dst, image.Pt(area.Min.X, area.Min.Y+theme.MinText), w.accent, line)
		}})
	}
}

func (w *Writer) Heading(label string) {
	lines := Break(func(l string) int { return w.fonts.Bold.Width(theme.EventDialogTitle, l) }, w.width, label, w.tight)
	for i, line := range lines {
		height := theme.EventDialogTitleH
		if i < len(lines)-1 {
			height = theme.EventDialogTitleLine
		}
		w.Add(Block{height, func(dst *image.RGBA, area image.Rectangle) {
			w.fonts.Bold.Draw(dst, image.Pt(area.Min.X, area.Min.Y+theme.EventDialogTitle), theme.EventDialogTitle, theme.Text, line)
		}})
	}
}

// Paragraph gets a dot in front when it has an indent.
func (w *Writer) Paragraph(ink color.RGBA, indent int, label string) {
	for i, line := range Break(func(l string) int { return w.fonts.Regular.Width(w.size, l) }, w.width-indent, label, w.tight) {
		w.Add(Block{w.line, func(dst *image.RGBA, area image.Rectangle) {
			middle := (area.Min.Y + area.Max.Y) / 2
			if i == 0 && indent > 0 {
				dot := image.Rect(0, 0, theme.EventDialogBullet, theme.EventDialogBullet).Add(image.Pt(area.Min.X, middle-theme.EventDialogBullet/2))
				paint.Rounded(dst, dot, theme.EventDialogBullet/2, w.accent)
			}
			w.fonts.Regular.Draw(dst, image.Pt(area.Min.X+indent, area.Min.Y+w.size), w.size, ink, line)
		}})
	}
}

// Panel sets one fact apart in a box of its own.
func (w *Writer) Panel(label, value string) {
	pad := theme.EventCardPad
	lines := Break(func(l string) int { return w.fonts.Bold.Width(w.size, l) }, w.width-2*pad, value, w.tight)
	w.Add(Block{(len(lines)+1)*w.line + pad, func(dst *image.RGBA, area image.Rectangle) {
		paint.Rounded(dst, area, theme.EventButtonRadius, theme.EventDialogPanel)
		at := image.Pt(area.Min.X+pad, area.Min.Y+pad/2+w.size)
		w.fonts.Regular.Draw(dst, at, theme.MinText, theme.EventMuted, label)
		for _, line := range lines {
			at.Y += w.line
			w.fonts.Bold.Draw(dst, at, w.size, theme.Text, line)
		}
	}})
}

// Break wraps at spaces and splits a word that is wider than a line.
// Tight fills every line and splits words anywhere.
func Break(measure func(string) int, width int, label string, tight bool) (lines []string) {
	line := ""
	for _, word := range strings.Fields(label) {
		next := strings.TrimPrefix(line+" "+word, " ")
		if measure(next) > width && line != "" && !tight {
			lines = append(lines, line)
			next = word
		}
		for measure(next) > width {
			letters := []rune(next)
			kept := max(1, sort.Search(len(letters), func(n int) bool { return measure(string(letters[:n+1])) > width }))
			if kept == len(letters) {
				break
			}
			lines = append(lines, string(letters[:kept]))
			next = strings.TrimSpace(string(letters[kept:]))
		}
		line = next
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// Buttons ends at the right of the box and gives the area to show. The filled
// button has the accent, the focused one the ring.
func Buttons(dst *image.RGBA, fonts hero.Type, accent color.RGBA, box image.Rectangle, labels []string, focus, filled int) image.Rectangle {
	body := box.Inset(theme.EventDialogPad)
	row := image.Rect(body.Min.X, body.Max.Y-theme.EventDialogButtonH, body.Max.X, body.Max.Y).Inset(-theme.EventDialogRingGap - theme.EventDialogRing)
	paint.Fill(dst, row, theme.EventDialog)
	corner := image.Pt(body.Max.X, body.Max.Y-theme.EventDialogButtonH)
	for i := len(labels) - 1; i >= 0; i-- {
		width := fonts.Bold.Width(theme.EventLabelSize, labels[i]) + 2*theme.EventActionPad
		area := image.Rect(corner.X-width, corner.Y, corner.X, corner.Y+theme.EventDialogButtonH)
		fill, ink := theme.EventDialog, theme.Text
		if i == filled {
			fill, ink = accent, theme.EventInk
		}
		if i == focus {
			ring := area.Inset(-theme.EventDialogRingGap - theme.EventDialogRing)
			paint.Outlined(dst, ring, theme.EventButtonRadius+theme.EventDialogRingGap+theme.EventDialogRing, theme.EventDialogRing, theme.Text, theme.EventDialog)
		}
		paint.Rounded(dst, area, theme.EventButtonRadius, fill)
		fonts.Bold.Draw(dst, image.Pt(area.Min.X+theme.EventActionPad, fonts.Bold.CenteredBaseline(theme.EventLabelSize, (area.Min.Y+area.Max.Y)/2, "A")),
			theme.EventLabelSize, ink, labels[i])
		corner.X = area.Min.X - theme.EventCardPad
	}
	return row
}

// Dim darkens the page behind a dialog.
func Dim(dst *image.RGBA) {
	var dark [3][256]uint8
	shade := theme.EventBackdrop
	cover := int(shade.A)
	for value := range 256 {
		for i, ink := range [...]uint8{shade.R, shade.G, shade.B} {
			dark[i][value] = uint8((value*(255-cover) + int(ink)*cover + 127) / 255)
		}
	}
	for i := 0; i+3 < len(dst.Pix); i += 4 {
		pixel := dst.Pix[i : i+3 : i+3]
		pixel[0], pixel[1], pixel[2] = dark[0][pixel[0]], dark[1][pixel[1]], dark[2][pixel[2]]
	}
}
