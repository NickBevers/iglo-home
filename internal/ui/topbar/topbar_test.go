package topbar

import (
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/homebutton"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// What a clock leaves outside its bounds would stay on screen a minute later.
func TestClockStaysInItsBounds(t *testing.T) {
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	bounds := ClockBounds()
	if button := homebutton.Bounds(); bounds.Overlaps(button) {
		t.Errorf("the clock at %v lies on the Home button at %v", bounds, button)
	}
	header := image.Rect(theme.SectionHomeLeft, 0, theme.Width, theme.HeaderBaseline+2*theme.HeaderSpacing)
	for minute := range 24 * 60 {
		dst := image.NewRGBA(header)
		now := time.Date(2026, 12, 31, 0, minute, 0, 0, time.UTC)
		WriteClock(dst, fonts, now)
		for i := 3; i < len(dst.Pix); i += 4 {
			at := header.Min.Add(image.Pt(i%dst.Stride/4, i/dst.Stride))
			if dst.Pix[i] != 0 && !at.In(bounds) {
				t.Errorf("%s reaches %v, outside %v", now.Format(theme.ClockFormat), at, bounds)
				break
			}
		}
	}
}
