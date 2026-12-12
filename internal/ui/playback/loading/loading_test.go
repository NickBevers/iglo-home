package loading

import (
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestSpinnerKeepsOneArcThroughAFullTurn(t *testing.T) {
	_, indicator, err := New(Details{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for step := range 360 / theme.LoadingSpinnerStep {
		active := 0
		for _, pixel := range indicator.ring {
			if indicator.spinner.RGBAAt(pixel.x, pixel.y) == theme.Focus {
				active++
			}
		}
		// Rasterization slightly varies around the ring. An arc of 90 degrees
		// should still cover about a quarter at each step.
		if active*100 < len(indicator.ring)*20 || active*100 > len(indicator.ring)*30 {
			t.Fatalf("step %d lit %d of %d pixels", step, active, len(indicator.ring))
		}
		indicator.Advance()
	}
}
