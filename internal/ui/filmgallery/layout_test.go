package filmgallery

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestLandingFocusMovesBetweenShelves(t *testing.T) {
	layout := Layout{Navigation: 6, Pills: true, Landing: &Landing{ResumeEnd: 10, NextEnd: 12}}
	focus := 6
	for _, move := range []struct {
		key input.Kind
		to  int
	}{
		{input.Left, 6}, {input.Right, 7}, {input.Down, 11},
		{input.Right, 11}, {input.Down, 13}, {input.Up, 11}, {input.Up, 7}, {input.Up, 0},
		{input.Down, 7},
	} {
		focus = layout.Move(14, focus, move.key)
		layout.FollowNav(focus)
		if focus != move.to {
			t.Fatalf("%v focused %d, want %d", move.key, focus, move.to)
		}
	}
	layout.Landing.ResumeEnd = 6
	layout.Landing.NextEnd = 6
	layout.GridFocus = 0
	if got := layout.Move(8, 0, input.Down); got != 6 {
		t.Fatalf("moving through empty shelves focused %d", got)
	}
}

func TestLibraryFocusReturnsToPreviousRowBeforeTabs(t *testing.T) {
	layout := Layout{Navigation: 6}
	if got := layout.Move(18, 14, input.Up); got != 7 {
		t.Fatalf("up from the second poster row focused %d", got)
	}
	if got := layout.Move(18, 7, input.Up); got != 1 {
		t.Fatalf("up from the first poster row focused %d", got)
	}
	if got := layout.Move(18, 12, input.Right); got != 12 {
		t.Fatalf("right wrapped to another row at %d", got)
	}
	if first, last := layout.Visible(18, 13); first != 13 || last != 18 {
		t.Fatalf("visible range %d–%d", first, last)
	}
}

func TestPillsKeysLikeTheCategoriesOfAConsole(t *testing.T) {
	layout := Layout{Navigation: 6, Active: 1, Pills: true}
	search := layout.SearchIndex()
	grid := layout.Navigation + layout.Columns() + 2
	for _, step := range []struct {
		from int
		key  input.Kind
		to   int
	}{
		{1, input.Left, 0}, {0, input.Left, 0}, {1, input.Right, 2}, {4, input.Right, 4},
		{1, input.Down, 6}, {1, input.Up, search}, {search, input.Down, 1}, {search, input.Up, search},
		{6, input.Up, 1}, {9, input.Up, 1}, {grid, input.Up, 8}, {6, input.Left, 6}, {grid, input.Back, 1},
	} {
		if got := layout.Move(40, step.from, step.key); got != step.to {
			t.Errorf("%v from %d = %d, want %d", step.key, step.from, got, step.to)
		}
	}
}

func TestPillsReturnToTheRowOfTheShelf(t *testing.T) {
	layout := Layout{Navigation: 9, Active: 4, Pills: true}
	grid := layout.Navigation + layout.Columns()*3
	layout.FollowNav(grid)
	before, _ := layout.Visible(60, grid)
	focus := layout.Move(60, grid, input.Back)
	layout.FollowNav(focus)
	if after, _ := layout.Visible(60, focus); focus != layout.Active || after != before {
		t.Fatalf("the pills at %d scrolled from %d", focus, before)
	}
	if got := layout.Move(60, focus, input.Down); got != grid {
		t.Fatalf("Down from the pills should restore %d, got %d", grid, got)
	}
}

func TestPosterLinesHoldSevenAndTheNextLooksOut(t *testing.T) {
	layout := Layout{Navigation: 3, Pills: true}
	if first, end := layout.Visible(40, 3); first != 3 || end != 17 {
		t.Fatalf("first line: %d to %d", first, end)
	}
	if first, _ := layout.Visible(40, 10); first != 10 {
		t.Fatalf("the second line should come up, got %d", first)
	}
}

func TestLandingKeepsTheSelectedShelfOnScreen(t *testing.T) {
	for _, ends := range [][2]int{{2, 4}, {0, 2}, {0, 0}, {2, 2}, {2, 6}, {6, 6}, {0, 6}} {
		layout := Layout{Navigation: 0, Landing: &Landing{ResumeEnd: ends[0], NextEnd: ends[1]}}
		const count = 6
		for focus := range count {
			top := layout.topShelf(count, focus)
			box := layout.landingBox(count, focus, top)
			if box.Min.Y-ringReach < theme.FilmShelvesTop || box.Max.Y+ringReach > theme.FilmShelfBottom {
				t.Fatalf("shelves %v, card %d at %v", ends, focus, box)
			}
		}
	}
}
