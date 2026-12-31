package eventscene

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// block is one part of a dialog, from top to bottom.
type block struct {
	height int
	draw   func(dst *image.RGBA, area image.Rectangle)
}

// layout is a dialog that is ready to draw.
type layout struct {
	box    image.Rectangle
	blocks []block
	fits   bool
}

// layout takes the first size that shows the whole text. Only when none does
// it cuts words anywhere, to use every line in full.
func (s *Screen) layout(view View) (result layout) {
	for _, tight := range [...]bool{false, true} {
		for i, size := range theme.EventDialogLayouts {
			if tight && i < len(theme.EventDialogLayouts)-1 {
				continue
			}
			result.blocks = s.blocks(view, size.Width-2*theme.EventDialogPad, size.Text, size.Line, tight)
			height := 2 * theme.EventDialogPad
			if len(view.Buttons) > 0 {
				height += 2*theme.EventDialogGap + theme.EventDialogButtonH
			}
			for _, b := range result.blocks {
				height += b.height
			}
			room := theme.Height - 2*theme.SafeY
			result.fits = height <= room
			height = min(height, room)
			left, top := (theme.Width-size.Width)/2, (theme.Height-height)/2
			result.box = image.Rect(left, top, left+size.Width, top+height)
			if result.fits {
				return result
			}
		}
	}
	return result
}

// Fits says whether the dialog shows its whole text.
func (s *Screen) Fits(view View) bool { return s.layout(view).fits }

// breakLines wraps at spaces and splits a word that is wider than a line.
// Tight fills every line and splits words anywhere.
func breakLines(measure func(string) int, width int, label string, tight bool) (lines []string) {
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

func (s *Screen) blocks(view View, width, size, lineHeight int, tight bool) (blocks []block) {
	for _, line := range breakLines(s.hero.MetaWidth, width, strings.ToUpper(view.Title), tight) {
		blocks = append(blocks, block{theme.EventDialogMetaH, func(dst *image.RGBA, area image.Rectangle) {
			s.hero.Meta(dst, image.Pt(area.Min.X, area.Min.Y+theme.MinText), s.accent, line)
		}})
	}
	gap := func(height int) { blocks = append(blocks, block{height: height}) }
	paragraph := func(ink color.RGBA, indent int, label string) {
		for i, line := range breakLines(func(l string) int { return s.fonts.Width(size, l) }, width-indent, label, tight) {
			blocks = append(blocks, block{lineHeight, func(dst *image.RGBA, area image.Rectangle) {
				middle := (area.Min.Y + area.Max.Y) / 2
				if i == 0 && indent > 0 {
					dot := image.Rect(0, 0, theme.EventDialogBullet, theme.EventDialogBullet).Add(image.Pt(area.Min.X, middle-theme.EventDialogBullet/2))
					paint.Rounded(dst, dot, theme.EventDialogBullet/2, s.accent)
				}
				s.fonts.Draw(dst, image.Pt(area.Min.X+indent, area.Min.Y+size), size, ink, line)
			}})
		}
	}
	panel := func(label, value string) {
		pad := theme.EventCardPad
		lines := breakLines(func(l string) int { return s.bold.Width(size, l) }, width-2*pad, value, tight)
		blocks = append(blocks, block{(len(lines)+1)*lineHeight + pad, func(dst *image.RGBA, area image.Rectangle) {
			paint.Rounded(dst, area, theme.EventButtonRadius, theme.EventDialogPanel)
			at := image.Pt(area.Min.X+pad, area.Min.Y+pad/2+size)
			s.fonts.Draw(dst, at, theme.MinText, theme.EventMuted, label)
			for _, line := range lines {
				at.Y += lineHeight
				s.bold.Draw(dst, at, size, theme.Text, line)
			}
		}})
	}
	words := wordsOf(view.Events[view.Selected])
	heading := map[Step]string{Review: "Review event", Applying: "Applying event", Ready: words.ready, Failed: "The event was not confirmed"}[view.Step]
	blocks = append(blocks, block{theme.EventDialogTitleH, func(dst *image.RGBA, area image.Rectangle) {
		s.bold.Draw(dst, image.Pt(area.Min.X, area.Min.Y+theme.EventDialogTitle), theme.EventDialogTitle, theme.Text, heading)
	}})
	switch view.Step {
	case Review:
		for _, line := range view.Lines {
			paragraph(theme.EventMuted, theme.EventDialogIndent, line)
			gap(theme.EventDialogGap / 3)
		}
		gap(theme.EventDialogGap / 2)
		panel(words.where, view.Collect)
		gap(theme.EventDialogGap)
		paragraph(theme.EventNote, 0, "Your main save stays as it is.")
	case Applying:
		paragraph(theme.EventMuted, 0, "To your event save. Your main save stays as it is.")
		gap(theme.EventDialogGap)
		blocks = append(blocks, s.applyBlocks(view)...)
	case Ready:
		paragraph(theme.EventMuted, 0, view.Collect)
		gap(theme.EventDialogGap)
		saved := "Event save"
		if view.Place != "" {
			saved += ", " + view.Place
		}
		panel("Saved to", saved)
		gap(theme.EventDialogGap)
		paragraph(theme.EventNote, 0, words.start)
	case Failed:
		paragraph(theme.EventMuted, 0, view.Collect)
	}
	if view.Notice != "" && view.Step != Applying {
		gap(theme.EventDialogGap)
		paragraph(theme.Pending, 0, view.Notice)
	}
	return blocks
}

func (s *Screen) drawDialog(dst *image.RGBA, view View) {
	plan := s.layout(view)
	box := plan.box
	paint.Outlined(dst, box, theme.EventDialogRadius, theme.EventDialogBorder, theme.EventDialogEdge, theme.EventDialog)
	body := box.Inset(theme.EventDialogPad)
	if len(view.Buttons) > 0 {
		s.drawButtons(dst, view, box)
		body.Max.Y -= theme.EventDialogButtonH + theme.EventDialogGap
	}
	clipped := dst.SubImage(body).(*image.RGBA)
	y := body.Min.Y
	for _, b := range plan.blocks {
		if b.draw != nil {
			b.draw(clipped, image.Rect(body.Min.X, y, body.Max.X, y+b.height))
		}
		y += b.height
	}
	if view.Step == Applying {
		s.apply.shown = -1
		s.advanceApply(dst, view)
	}
}

// DrawButtons shows a new focus in the dialog that is on screen.
func (s *Screen) DrawButtons(dst *image.RGBA, view View) image.Rectangle {
	return s.drawButtons(dst, view, s.layout(view).box)
}

// drawButtons ends at the right. The last button is the main one.
func (s *Screen) drawButtons(dst *image.RGBA, view View, box image.Rectangle) image.Rectangle {
	body := box.Inset(theme.EventDialogPad)
	row := image.Rect(body.Min.X, body.Max.Y-theme.EventDialogButtonH, body.Max.X, body.Max.Y).Inset(-theme.EventDialogRingGap - theme.EventDialogRing)
	paint.Fill(dst, row, theme.EventDialog)
	corner := image.Pt(body.Max.X, body.Max.Y-theme.EventDialogButtonH)
	for i := len(view.Buttons) - 1; i >= 0; i-- {
		label := view.Buttons[i]
		width := s.bold.Width(theme.EventLabelSize, label) + 2*theme.EventActionPad
		area := image.Rect(corner.X-width, corner.Y, corner.X, corner.Y+theme.EventDialogButtonH)
		fill, ink := theme.EventDialog, theme.Text
		if i == len(view.Buttons)-1 {
			fill, ink = s.accent, theme.EventInk
		}
		if i == view.Focus {
			ring := area.Inset(-theme.EventDialogRingGap - theme.EventDialogRing)
			paint.Outlined(dst, ring, theme.EventButtonRadius+theme.EventDialogRingGap+theme.EventDialogRing, theme.EventDialogRing, theme.Text, theme.EventDialog)
		}
		paint.Rounded(dst, area, theme.EventButtonRadius, fill)
		s.bold.Draw(dst, image.Pt(area.Min.X+theme.EventActionPad, s.bold.CenteredBaseline(theme.EventLabelSize, (area.Min.Y+area.Max.Y)/2, "A")),
			theme.EventLabelSize, ink, label)
		corner.X = area.Min.X - theme.EventCardPad
	}
	return row
}

var stages = [...]struct {
	label   string
	percent int
	time    time.Duration
}{
	{"Sending event", theme.EventCheckPercent, theme.EventCheckTime},
	{"Adding event", theme.EventAddPercent, theme.EventAddTime},
	{"Waiting for confirmation", theme.EventVerifyPercent, theme.EventVerifyTime},
	{"Event added", 100, theme.EventDoneTime},
}

const verified = len(stages) - 1

func (st State) lastStage(animated bool) time.Time {
	early := time.Duration(verified) * theme.EventStillStep
	if animated {
		early = theme.EventCheckTime + theme.EventAddTime + theme.EventVerifyTime
	}
	at := st.Start.Add(early)
	if st.Confirmed.After(at) {
		return st.Confirmed
	}
	return at
}

// Finished says that the server confirmed and the last stage was on screen.
func (st State) Finished(now time.Time, animated bool) bool {
	return !st.Confirmed.IsZero() && !now.Before(st.lastStage(animated).Add(theme.EventDoneTime))
}

// progress gives the stage and the bar, which waits below the last stage
// until the server confirmed.
func (st State) progress(now time.Time, animated bool) (stage int, percent float64) {
	if last := st.lastStage(animated); !st.Confirmed.IsZero() && !now.Before(last) {
		part := 1.0
		if animated {
			part = min(1, float64(now.Sub(last))/float64(theme.EventDoneFill))
		}
		return verified, theme.EventVerifyPercent + (100-theme.EventVerifyPercent)*part
	}
	passed, before := now.Sub(st.Start), 0.0
	for i, stage := range stages[:verified] {
		target := float64(stage.percent)
		length := stage.time
		if !animated {
			length = theme.EventStillStep
		}
		if passed < length {
			if !animated {
				return i, target
			}
			return i, before + (target-before)*max(0, float64(passed)/float64(length))
		}
		passed, before = passed-length, target
	}
	return verified - 1, before
}

// applyView holds what the frames of an apply draw over.
type applyView struct {
	well    *image.RGBA
	wellAt  image.Rectangle
	moving  image.Rectangle
	status  image.Rectangle
	percent image.Rectangle
	bar     image.Rectangle
	stage   int
	shown   int // the percent on screen, or -1 for none
	filled  int
}

func (s *Screen) applyBlocks(view View) []block {
	s.apply.wellAt = image.Rectangle{}
	var blocks []block
	if view.Animated {
		blocks = append(blocks, block{theme.EventWellHeight, func(dst *image.RGBA, area image.Rectangle) {
			s.drawWell(area)
			draw.Draw(dst, area, s.apply.well, area.Min, draw.Src)
			middle := image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)
			reach := theme.EventRing + theme.EventRing/2
			s.apply.wellAt = area
			s.apply.moving = image.Rect(middle.X-reach, area.Min.Y, middle.X+reach, area.Max.Y)
		}}, block{height: theme.EventDialogGap})
	}
	return append(blocks, block{theme.EventStatusHeight, func(_ *image.RGBA, area image.Rectangle) {
		s.apply.status, s.apply.percent = area, area
		s.apply.status.Max.X -= theme.EventPercentWidth
		s.apply.percent.Min.X = s.apply.status.Max.X
	}}, block{theme.EventBarHeight + theme.EventDialogGap, func(_ *image.RGBA, area image.Rectangle) {
		area.Max.Y = area.Min.Y + theme.EventBarHeight
		s.apply.bar = area
	}})
}

// drawWell paints the glow behind the save icon once.
func (s *Screen) drawWell(area image.Rectangle) {
	well := image.NewRGBA(area)
	glow := [4]uint8{theme.EventWell.R, theme.EventWell.G, theme.EventWell.B, 255}
	mix(glow[:], s.accent, int(theme.EventGlowMix))
	center := color.NRGBA{R: glow[0], G: glow[1], B: glow[2], A: 255}
	paint.Fill(well, area, theme.EventDialog)
	halfX, halfY := float64(area.Dx())/2, float64(area.Dy())/2
	radius := float64(theme.EventCardPad)
	for y := range area.Dy() {
		for x := range area.Dx() {
			dx, dy := math.Abs(float64(x)+.5-halfX), math.Abs(float64(y)+.5-halfY)
			if cx, cy := dx-halfX+radius, dy-halfY+radius; cx > 0 && cy > 0 && cx*cx+cy*cy > radius*radius {
				continue
			}
			far := math.Hypot(dx/halfX, dy/halfY) / math.Sqrt2 * 100 / theme.EventWellGlow
			ink := blend(center, color.NRGBA(theme.EventWell), min(1, far))
			well.SetRGBA(area.Min.X+x, area.Min.Y+y, color.RGBA(ink))
		}
	}
	s.apply.well = well
}

func (s *Screen) advanceApply(dst *image.RGBA, view View) []image.Rectangle {
	s.damage = s.damage[:0]
	if !s.apply.wellAt.Empty() {
		s.drawGift(dst, view)
		s.damage = append(s.damage, s.apply.moving)
	}
	stage, value := view.progress(view.Now, view.Animated)
	percent, first := int(value), s.apply.shown < 0
	if first || stage != s.apply.stage {
		paint.Fill(dst, s.apply.status, theme.EventDialog)
		s.fonts.Draw(dst, image.Pt(s.apply.status.Min.X, s.apply.status.Min.Y+theme.EventStatusText), theme.EventStatusText, theme.EventMuted, stages[stage].label)
		s.apply.stage = stage
		s.damage = append(s.damage, s.apply.status)
	}
	if percent != s.apply.shown {
		s.drawPercent(dst, percent)
		s.apply.shown = percent
		s.damage = append(s.damage, s.apply.percent)
	}
	filled := int(float64(s.apply.bar.Dx()) * value / 100)
	if first || filled != s.apply.filled {
		drawBar(dst, s.apply.bar, filled, s.accent)
		s.apply.filled = filled
		s.damage = append(s.damage, s.apply.bar)
	}
	return s.damage
}

// drawBar fills a track with round ends without new memory.
func drawBar(dst *image.RGBA, bar image.Rectangle, filled int, accent color.RGBA) {
	radius := bar.Dy() / 2
	for y := range bar.Dy() {
		away := float64(y) + .5 - float64(bar.Dy())/2
		inset := radius - int(math.Round(math.Sqrt(max(0, float64(radius*radius)-away*away))))
		row := dst.Pix[dst.PixOffset(bar.Min.X, bar.Min.Y+y):]
		for x := inset; x < bar.Dx()-inset; x++ {
			ink := theme.EventBarTrack
			if x < filled {
				ink = accent
			}
			row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = ink.R, ink.G, ink.B, 255
		}
	}
}

// drawGift drops the event into the save icon and sends a ring out from it.
// The ring keeps coming while the server takes its time.
func (s *Screen) drawGift(dst *image.RGBA, view View) {
	area := s.apply.moving
	for y := area.Min.Y; y < area.Max.Y; y++ {
		copy(dst.Pix[dst.PixOffset(area.Min.X, y):][:4*area.Dx()], s.apply.well.Pix[s.apply.well.PixOffset(area.Min.X, y):])
	}
	middle := image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)
	passed := view.Now.Sub(view.Start)
	if ripple := passed - theme.EventRippleDelay; ripple >= 0 {
		out := part(ripple%theme.EventRippleTime, theme.EventRippleTime)
		out = 1 - (1-out)*(1-out)
		s.stencil.draw(dst, area, ring, middle, theme.EventRing*(.62+1.08*out), 0, s.accent, s.accent, int(204*(1-out)))
	}
	s.stencil.draw(dst, area, save, middle, theme.EventSaveIcon, 0, s.accent, s.accent, 255)
	fall := part(passed-theme.EventDropDelay, theme.EventDropTime) / .85
	if fall <= 0 || fall >= 1 {
		return
	}
	drop := fall * fall
	strength := min(1, fall*4, (1-fall)*3)
	event := view.Events[view.Selected]
	middle.Y += int(math.Round(theme.EventWellHeight * (-.36 + .40*drop)))
	s.stencil.draw(dst, area, iconOf(event), middle, theme.EventGiftIcon*(1-.45*drop), tilt, s.accent, palettes[lookOf(event)].Mark, int(255*strength))
}

func part(passed, whole time.Duration) float64 {
	return min(1, max(0, float64(passed)/float64(whole)))
}

const digits = "0123456789%"

// drawDigits keeps the characters of the percentage, so a frame needs no text
// drawing.
func (s *Screen) drawDigits() {
	for i, r := range digits {
		area := image.Rect(0, 0, s.fonts.Width(theme.EventStatusText, string(r)), theme.EventStatusHeight)
		glyph := image.NewRGBA(area)
		s.fonts.Draw(glyph, image.Pt(0, theme.EventStatusText), theme.EventStatusText, color.RGBA{A: 255}, string(r))
		s.digits[i] = image.NewAlpha(area)
		draw.Draw(s.digits[i], area, glyph, image.Point{}, draw.Src)
	}
}

func (s *Screen) drawPercent(dst *image.RGBA, percent int) {
	area := s.apply.percent
	fillRow := func(y int) {
		row := dst.Pix[dst.PixOffset(area.Min.X, y):][:4*area.Dx()]
		for x := 0; x < len(row); x += 4 {
			row[x], row[x+1], row[x+2], row[x+3] = theme.EventDialog.R, theme.EventDialog.G, theme.EventDialog.B, 255
		}
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		fillRow(y)
	}
	right, glyph := area.Max.X, len(digits)-1
	for {
		mask := s.digits[glyph]
		right -= mask.Rect.Dx()
		stamp(dst, mask.Rect.Add(image.Pt(right, area.Min.Y)), mask, image.Point{}, theme.EventMuted, 255)
		if glyph < 10 {
			if percent /= 10; percent == 0 {
				return
			}
		}
		glyph = percent % 10
	}
}
