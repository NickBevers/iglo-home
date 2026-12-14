package idlemark

import (
	"image"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestPositions(t *testing.T) {
	safe := image.Rect(theme.Left, theme.SafeY, theme.Right, theme.Bottom)
	for pos := 0; pos < 35; pos++ {
		rect := Bounds(pos)
		if !rect.In(safe) {
			t.Fatal("outside safe area", rect)
		}
		for prev := 0; prev < pos; prev++ {
			if rect.Overlaps(Bounds(prev)) {
				t.Fatalf("positions %d and %d overlap", prev, pos)
			}
		}
	}
	if Bounds(35) != Bounds(0) {
		t.Fatal("mark did not return to center")
	}
}
