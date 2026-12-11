package filmgallery

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
)

func TestLandingFocusMovesBetweenShelves(t *testing.T) {
	layout := Layout{Navigation: 6, Landing: &Landing{ResumeEnd: 10, NextEnd: 12}}
	focus := 6
	for _, move := range []struct {
		key input.Kind
		to  int
	}{
		{input.Left, 6}, {input.Right, 7}, {input.Down, 11},
		{input.Right, 12}, {input.Up, 8}, {input.Up, 2},
		{input.Down, 8},
	} {
		focus = layout.Move(14, focus, move.key)
		if focus != move.to {
			t.Fatalf("%v focused %d, want %d", move.key, focus, move.to)
		}
	}
	layout.Landing.ResumeEnd = 6
	layout.Landing.NextEnd = 6
	if got := layout.Move(8, 0, input.Down); got != 6 {
		t.Fatalf("moving through empty shelves focused %d", got)
	}
}

func TestLibraryFocusReturnsToPreviousRowBeforeTabs(t *testing.T) {
	layout := Layout{Navigation: 6}
	if got := layout.Move(18, 12, input.Up); got != 7 {
		t.Fatalf("up from the second poster row focused %d", got)
	}
	if got := layout.Move(18, 7, input.Up); got != 1 {
		t.Fatalf("up from the first poster row focused %d", got)
	}
	if got := layout.Move(18, 10, input.Right); got != 10 {
		t.Fatalf("right wrapped to another row at %d", got)
	}
	if first, last := layout.Visible(18, 12); first != 11 || last != 18 {
		t.Fatalf("visible range %d–%d", first, last)
	}
}
