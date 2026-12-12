package filmgallery

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestGroupedSearchFocusSkipsSectionHeadings(t *testing.T) {
	groups := NewResultGroups([]ResultGroup{
		{Title: "Movies", Start: 1, End: 3},
		{Title: "Episodes", Start: 3, End: 6},
	})
	layout := Layout{Navigation: 1, Cards: Rows, Results: groups}
	for _, move := range []struct {
		from int
		kind input.Kind
		want int
	}{
		{0, input.Down, 1},
		{2, input.Down, 4},
		{4, input.Down, 5},
		{5, input.Up, 3},
		{1, input.Up, 0},
	} {
		if got := layout.Move(6, move.from, move.kind); got != move.want {
			t.Errorf("move %v from %d = %d, want %d", move.kind, move.from, got, move.want)
		}
	}
	if first, last := layout.Visible(6, 5); first != 3 || last != 6 {
		t.Fatalf("last episode viewport = %d to %d", first, last)
	}
	if box := resultBox(groups, 3, 3); box.Dy() != theme.FilmResultCardHeight ||
		box.Min.Y != theme.FilmGridTop+theme.MinText+theme.FilmResultHeadingHeight {
		t.Fatalf("episode section height or heading spacing is wrong: %v", box)
	}
}
