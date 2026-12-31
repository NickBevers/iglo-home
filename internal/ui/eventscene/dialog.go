package eventscene

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/dialog"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

func (s *Screen) layout(view View) dialog.Layout {
	return dialog.Plan(s.hero, s.accent, len(view.Buttons) > 0, func(w *dialog.Writer) { s.write(w, view) })
}

// Fits says whether the dialog shows its whole text.
func (s *Screen) Fits(view View) bool { return s.layout(view).Fits }

func (s *Screen) write(w *dialog.Writer, view View) {
	words := wordsOf(view.Events[view.Selected])
	w.Meta(view.Title)
	w.Heading(map[Step]string{Review: "Review event", Applying: "Applying event", Ready: words.ready, Failed: "The event was not confirmed"}[view.Step])
	switch view.Step {
	case Review:
		for _, line := range view.Lines {
			w.Paragraph(theme.EventMuted, theme.EventDialogIndent, line)
			w.Gap(theme.EventDialogGap / 3)
		}
		w.Gap(theme.EventDialogGap / 2)
		w.Panel(words.where, view.Collect)
		w.Gap(theme.EventDialogGap)
		w.Paragraph(theme.EventNote, 0, "Your main save stays as it is.")
	case Applying:
		w.Paragraph(theme.EventMuted, 0, "To your event save. Your main save stays as it is.")
		w.Gap(theme.EventDialogGap)
		w.Add(s.applyBlocks(view)...)
	case Ready:
		w.Paragraph(theme.EventMuted, 0, view.Collect)
		w.Gap(theme.EventDialogGap)
		saved := "Event save"
		if view.Place != "" {
			saved += ", " + view.Place
		}
		w.Panel("Saved to", saved)
		w.Gap(theme.EventDialogGap)
		w.Paragraph(theme.EventNote, 0, words.start)
	case Failed:
		w.Paragraph(theme.EventMuted, 0, view.Collect)
	}
	if view.Notice != "" && view.Step != Applying {
		w.Gap(theme.EventDialogGap)
		w.Paragraph(theme.Pending, 0, view.Notice)
	}
}

func (s *Screen) drawDialog(dst *image.RGBA, view View) {
	plan := s.layout(view)
	plan.Draw(dst)
	if len(view.Buttons) > 0 {
		s.drawButtons(dst, view, plan.Box)
	}
	if view.Step == Applying {
		s.apply.shown = -1
		s.advanceApply(dst, view)
	}
}

// DrawButtons shows a new focus in the dialog that is on screen.
func (s *Screen) DrawButtons(dst *image.RGBA, view View) image.Rectangle {
	return s.drawButtons(dst, view, s.layout(view).Box)
}

// The last button is the main one.
func (s *Screen) drawButtons(dst *image.RGBA, view View, box image.Rectangle) image.Rectangle {
	return dialog.Buttons(dst, s.hero, s.accent, box, view.Buttons, view.Focus, len(view.Buttons)-1)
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

func (s *Screen) applyBlocks(view View) []dialog.Block {
	s.apply.wellAt = image.Rectangle{}
	var blocks []dialog.Block
	if view.Animated {
		blocks = append(blocks, dialog.Block{Height: theme.EventWellHeight, Draw: func(dst *image.RGBA, area image.Rectangle) {
			s.drawWell(area)
			draw.Draw(dst, area, s.apply.well, area.Min, draw.Src)
			middle := image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)
			reach := theme.EventRing + theme.EventRing/2
			s.apply.wellAt = area
			s.apply.moving = image.Rect(middle.X-reach, area.Min.Y, middle.X+reach, area.Max.Y)
		}}, dialog.Block{Height: theme.EventDialogGap})
	}
	return append(blocks, dialog.Block{Height: theme.EventStatusHeight, Draw: func(_ *image.RGBA, area image.Rectangle) {
		s.apply.status, s.apply.percent = area, area
		s.apply.status.Max.X -= theme.EventPercentWidth
		s.apply.percent.Min.X = s.apply.status.Max.X
	}}, dialog.Block{Height: theme.EventBarHeight + theme.EventDialogGap, Draw: func(_ *image.RGBA, area image.Rectangle) {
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
