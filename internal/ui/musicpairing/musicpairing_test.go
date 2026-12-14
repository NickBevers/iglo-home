package musicpairing

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestRemaining(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := State{ExpiresAt: now.Add(5 * time.Minute)}
	for elapsed, expected := range map[time.Duration]int{
		0: 300, time.Second: 299, 5*time.Minute - time.Millisecond: 1,
		5 * time.Minute: 0, 6 * time.Minute: 0,
	} {
		if got := s.Remaining(now.Add(elapsed)); got != expected {
			t.Errorf("at %v: got %d seconds, want %d", elapsed, got, expected)
		}
	}
}

func TestCountdownCenteredAndClearsPreviousDigits(t *testing.T) {
	screen, err := New()
	if err != nil {
		t.Fatal(err)
	}
	bounds := image.Rect(0, 0, theme.Width, theme.Height)
	frame := image.NewRGBA(bounds)
	screen.DrawCountdown(frame, 600)
	area := screen.DrawCountdown(frame, 599)
	clean := image.NewRGBA(bounds)
	screen.DrawCountdown(clean, 599)
	if !bytes.Equal(frame.Pix, clean.Pix) {
		t.Fatal("countdown retained digits from the previous minute")
	}
	left, right := theme.Width, 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if frame.RGBAAt(x, y) != theme.MusicBackground {
				left = min(left, x)
				right = max(right, x)
			}
		}
	}
	if right <= left || left+right < theme.Width-5 || left+right > theme.Width+5 {
		t.Fatalf("countdown spans %d to %d, want centered text", left, right)
	}
}
