package musicbrowse

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestHorizontalSongColumns(t *testing.T) {
	songs := Shelf{Title: "Quick picks", Start: 2, End: 12, Columns: 2, RowsPerColumn: 4}
	layout := Layout{Nav: 2, Shelves: []Shelf{songs, {Title: "Albums", Start: 12, End: 14, Columns: 2, Cards: true}}}
	for _, test := range []struct {
		focus int
		key   input.Kind
		want  int
	}{
		{2, input.Down, 3}, {3, input.Right, 7}, {7, input.Right, 11},
		{11, input.Left, 7}, {11, input.Right, 11}, {11, input.Down, 13},
		{5, input.Down, 12}, {12, input.Up, 5}, {2, input.Up, 0},
	} {
		if got := layout.Move(14, test.focus, test.key); got != test.want {
			t.Errorf("from %d with %s got %d, want %d", test.focus, test.key, got, test.want)
		}
	}
	first, end := songs.visibleWithin(0, 0, 11, theme.Bottom-theme.MusicBrowseTop)
	if first != 6 || end != 12 || !layout.horizontalChanged(7, 11) {
		t.Fatalf("the third column should scroll into view, got visible rows %d to %d", first, end)
	}
}

func TestHeaderSearchKeepsTheSongSelection(t *testing.T) {
	layout := Layout{
		Nav: 4, HeaderSearch: true, BodyFocus: 5,
		Shelves: []Shelf{{Start: 4, End: 10, Columns: 2, RowsPerColumn: 4}},
	}
	for _, test := range []struct {
		focus int
		key   input.Kind
		want  int
	}{
		{4, input.Up, 0},
		{8, input.Up, 0},
		{0, input.Up, layout.SearchIndex()},
		{2, input.Up, layout.SearchIndex()},
		{2, input.Right, layout.SearchIndex()},
		{layout.SearchIndex(), input.Down, 5},
		{layout.SearchIndex(), input.Left, 2},
	} {
		if got := layout.Move(10, test.focus, test.key); got != test.want {
			t.Errorf("from %d with %s got %d, want %d", test.focus, test.key, got, test.want)
		}
	}
}

func TestArtistDirectoryShowsThreeCompleteRowsAndScrolls(t *testing.T) {
	const count = 16
	shelf := Shelf{Columns: 3, End: count, Directory: "Artist"}
	layout := Layout{Shelves: []Shelf{shelf}}
	focus := 1
	for _, want := range []int{4, 7, 10, 13, 15} {
		focus = layout.Move(count, focus, input.Down)
		if focus != want {
			t.Fatalf("focus = %d, want %d", focus, want)
		}
		first, end := layout.Visible(count, focus)
		wantFirst := max(0, (focus/3-2)*3)
		if first != wantFirst || end != min(count, wantFirst+9) {
			t.Fatalf("at %d, visible range = [%d, %d)", focus, first, end)
		}
		top := layout.top() + wantFirst/3*shelf.pitch() - layout.Scroll(focus)
		if top < layout.top() || top+2*shelf.pitch()+shelf.height() > theme.Bottom {
			t.Fatalf("at %d, first row starts at %d, three complete rows must fit", focus, top)
		}
	}
}
