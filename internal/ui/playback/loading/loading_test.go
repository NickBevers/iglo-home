package loading

import (
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestGameLoadingHidesVideoControls(t *testing.T) {
	video, _, err := New(Details{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	game, _, err := New(Details{Title: "Emerald", Status: "Starting game stream…", HideControls: true}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for name, area := range map[string]image.Rectangle{
		"cancel button": centered(theme.LoadingCancelY, theme.LoadingCancelWidth, theme.LoadingCancelHeight),
		"progress bar":  centered(theme.LoadingTrackY, theme.LoadingTrackWidth, theme.LoadingTrackHeight),
	} {
		visible := false
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				if game.RGBAAt(x, y) != theme.Background {
					t.Fatalf("game shows %s at (%d, %d)", name, x, y)
				}
				if video.RGBAAt(x, y) == theme.Focus {
					visible = true
				}
			}
		}
		if !visible {
			t.Errorf("video is missing the %s", name)
		}
	}
}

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
