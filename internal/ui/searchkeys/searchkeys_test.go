package searchkeys

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
)

func TestKeyboardKeepsNumbersOnTheirOwnRow(t *testing.T) {
	if Key(Move(8, input.Down)) != "R" || Key(Move(8, input.Right)) != "I" {
		t.Fatal("the last key of the nine-column letter row has the wrong neighbors")
	}
	if next := Move(25, input.Down); Key(next) != "9" || Key(Move(next, input.Down)) != "Search" {
		t.Fatalf("Down from Z reached %q, want 9 then Search", Key(next))
	}
	if next := Move(Submit, input.Left); Key(next) != "Delete" || Key(Move(next, input.Left)) != "Space" {
		t.Fatal("the keyboard controls are not in the expected order")
	}
}
