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
	if got := layout.Move(22, 17, input.Up); got != 8 {
		t.Fatalf("up from the second poster row focused %d", got)
	}
	if got := layout.Move(22, 8, input.Up); got != 2 {
		t.Fatalf("up from the first poster row focused %d", got)
	}
	if got := layout.Move(22, 14, input.Right); got != 14 {
		t.Fatalf("right wrapped to another row at %d", got)
	}
	if first, last := layout.Visible(30, 26); first != 15 || last != 30 {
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

func TestTwoPosterLinesOfNineAreWhole(t *testing.T) {
	layout := Layout{Navigation: 3, Pills: true}
	if layout.Columns() != 9 || layout.completeRows() != 2 {
		t.Fatalf("%d posters in a line, %d lines", layout.Columns(), layout.completeRows())
	}
	if first, _ := layout.Visible(40, 12); first != 3 {
		t.Fatalf("the second line should not scroll, got %d", first)
	}
	if first, _ := layout.Visible(40, 21); first != 12 {
		t.Fatalf("the third line should come up, got %d", first)
	}
	// Nothing of the third line of posters shows, and wide cards give a look.
	third := theme.FilmShelfTop + 2*(theme.FilmPosterCardHeight+theme.FilmRowGap)
	wide := theme.FilmShelfTop + 2*(theme.FilmWideHeight+theme.FilmRowGap)
	below := theme.FilmShelfTop + 2*theme.FilmPosterCardHeight + theme.FilmRowGap + ringReach
	if third < theme.FilmShelfBottom || theme.FilmShelfBottom-wide < theme.FilmPeek || below > theme.Bottom {
		t.Fatalf("poster line at %d, wide line at %d, ring at %d", third, wide, below)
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

func TestRingOfTheFirstLineIsWhole(t *testing.T) {
	if top := theme.FilmShelfTop - ringReach; shelfArea().Min.Y > top || top < theme.FilmPillTop+theme.GameGroupHeight {
		t.Fatalf("the shelf starts at %d, the ring at %d", shelfArea().Min.Y, top)
	}
}

// An empty shelf under the last titles says why it is empty.
func TestEmptyShelfUnderTheTitlesIsSeen(t *testing.T) {
	layout := Layout{Landing: &Landing{ResumeEnd: 5, NextEnd: 10}}
	for focus, want := range map[int]int{0: 0, 5: 1} {
		top := layout.topShelf(10, focus)
		if top != want {
			t.Errorf("focus %d: top shelf %d", focus, top)
		}
	}
	if !layout.shows(10, 2, layout.topShelf(10, 5)) {
		t.Error("the message of the third shelf is not on screen")
	}
}

// Only a line that starts on the shelf asks for its artwork.
func TestVisibleEndsWithTheShelf(t *testing.T) {
	for cards, want := range map[Cards]int{Posters: 18, Landscape: 15} {
		layout := Layout{Navigation: 3, Pills: true, Cards: cards}
		if first, end := layout.Visible(60, 3); first != 3 || end != first+want {
			t.Errorf("cards %d: %d to %d", cards, first, end)
		}
	}
}
