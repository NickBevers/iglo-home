package filmgallery

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestLandingFocusMovesBetweenShelves(t *testing.T) {
	layout := Layout{Navigation: 6, Landing: &Landing{ResumeEnd: 10, NextEnd: 12}}
	focus := 6
	for _, move := range []struct {
		key input.Kind
		to  int
	}{
		{input.Left, 6}, {input.Right, 7}, {input.Down, 11},
		{input.Right, 11}, {input.Down, 13}, {input.Up, 11}, {input.Up, 7}, {input.Up, 1},
		{input.Down, 7},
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

func TestSearchKeepsTheVisibleTabPage(t *testing.T) {
	layout := Layout{Navigation: 10}
	layout.FollowNav(8)
	if got := layout.Move(18, 8, input.Right); got != layout.SearchIndex() {
		t.Fatalf("Right = %d, want Search", got)
	}
	layout.FollowNav(layout.SearchIndex())
	if layout.NavFirst != 6 || layout.Move(18, layout.SearchIndex(), input.Left) != 8 {
		t.Fatalf("Search switched away from the second tab page: %+v", layout)
	}
	layout.FollowNav(2)
	if got := layout.Move(18, layout.SearchIndex(), input.Left); got != 5 {
		t.Fatalf("Left from Search on the first tab page = %d", got)
	}
}

func TestTwoColumnCardsDoNotWrapOnRight(t *testing.T) {
	layout := Layout{Navigation: 3, Active: 2, TabsOnly: true, Cards: Rows}
	if got := layout.Move(8, 4, input.Right); got != 4 {
		t.Fatalf("Right from the last column = %d, want 4", got)
	}
	if got := layout.Move(8, 4, input.Up); got != 2 {
		t.Fatalf("Up from the first row = %d, want the selected season", got)
	}
}

func TestRightAdvancesEpisodesAcrossRows(t *testing.T) {
	layout := Layout{Navigation: 2, TabsOnly: true, Cards: Rows, EpisodeOrder: true}
	for _, step := range []struct{ from, want int }{{2, 3}, {3, 4}, {4, 5}, {5, 5}} {
		if got := layout.Move(6, step.from, input.Right); got != step.want {
			t.Errorf("Right from %d = %d, want %d", step.from, got, step.want)
		}
	}
}

func TestCategoryScrollLeavesSearchOutsideViewport(t *testing.T) {
	layout := Layout{Navigation: 10, NavFirst: 6}
	area, shift := layout.ScrollRegion(14, 5, 6, 0)
	if area.Empty() || shift.X != area.Dx() || shift.Y != 0 || area.Max.X >= theme.Right {
		t.Fatalf("category slide = %v, %v", area, shift)
	}
}

func TestRailKeepsTheCurrentGridRow(t *testing.T) {
	layout := Layout{Navigation: 9, Active: 4, SideRail: true}
	grid := layout.Navigation + layout.Columns()*3
	layout.FollowNav(grid)
	before, _ := layout.Visible(40, grid)
	focus := layout.Move(40, grid, input.Left)
	if focus != layout.Active {
		t.Fatalf("Left from the grid should focus the active category, got %d", focus)
	}
	layout.FollowNav(focus)
	if after, _ := layout.Visible(40, focus); after != before {
		t.Fatalf("entering the rail scrolled from %d to %d", before, after)
	}
	if got := layout.Move(40, focus, input.Right); got != grid {
		t.Fatalf("Right from the rail should restore %d, got %d", grid, got)
	}
	if got := layout.Move(40, 0, input.Up); got != layout.SearchIndex() {
		t.Fatalf("Search should be above the first category, got %d", got)
	}
}

func TestUpFromFirstPosterRowFocusesHeaderSearch(t *testing.T) {
	layout := Layout{Navigation: 6, Active: 1, SideRail: true}
	if got := layout.Move(16, 6, input.Up); got != layout.SearchIndex() {
		t.Fatalf("Up from the first row focused %d instead of Search", got)
	}
	if got := layout.Move(16, layout.SearchIndex(), input.Left); got != layout.Active {
		t.Fatalf("Left from Search focused %d instead of the active category", got)
	}
}

func TestLandingUsesTheHeightOfEachShelf(t *testing.T) {
	for _, ends := range [][3]int{{0, 0, 0}, {1, 1, 2}, {0, 1, 2}, {1, 2, 3}} {
		layout := Layout{Landing: &Landing{ResumeEnd: ends[0], NextEnd: ends[1]}}
		tops := layout.landingTops(ends[2])
		shelves := layout.landingShelves(ends[2])
		for i := range 2 {
			height := theme.FilmLandingResumeHeight
			if shelves[i] == shelves[i+1] {
				height = theme.FilmLandingEmptyHeight
			}
			if gap := tops[i+1] - tops[i] - height; gap != theme.FilmLandingShelfGap {
				t.Fatalf("shelves %v have gap %d after shelf %d", ends, gap, i)
			}
		}
		if tops[2]+theme.FilmLandingRecentHeight > theme.Bottom {
			t.Fatalf("last shelf leaves the safe area for %v", ends)
		}
	}
}

func TestConsoleCarouselScrollsHorizontallyAndRestoresFocus(t *testing.T) {
	layout := Layout{Navigation: 2, HeaderSearch: true, Cards: Consoles, GridFirst: 2}
	const count = 7
	lastVisible := layout.Navigation + layout.Columns() - 1
	next := layout.Move(count, lastVisible, input.Right)
	if next != lastVisible+1 {
		t.Fatalf("Right selected %d, want %d", next, lastVisible+1)
	}
	first, end := layout.Visible(count, next)
	if first != layout.Navigation+1 || end-first != layout.Columns() {
		t.Fatalf("visible range = %d to %d", first, end)
	}
	_, shift := layout.ScrollRegion(count, lastVisible, next, layout.NavFirst)
	if shift.X <= 0 || shift.Y != 0 {
		t.Fatalf("expected a horizontal scroll, got %v", shift)
	}
	layout.GridFirst = first
	layout.FollowNav(next)
	search := layout.SearchIndex()
	if got := layout.Move(count, next, input.Up); got != search {
		t.Fatalf("Up selected %d, want search at %d", got, search)
	}
	if got := layout.Move(count, search, input.Down); got != next {
		t.Fatalf("Down selected %d, want %d", got, next)
	}
}
