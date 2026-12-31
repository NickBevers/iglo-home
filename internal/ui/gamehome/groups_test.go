package gamehome

import (
	"fmt"
	"slices"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hints"
)

var groupNames = []string{"All games", "Platform", "Action", "Adventure", "Role playing", "Shooting", "Fighting", "Racing", "Sports",
	"Puzzle and board", "Strategy", "Other games", "Japan only", "Extras"}

// groupView is a console with so many categories, and count games in the one
// that is open.
func groupView(t testing.TB, groups, at, count int) View {
	view := listView(t, Games, count, false)
	view.Groups = make([]Group, groups)
	for i := range groups {
		view.Groups[i] = Group{Key: fmt.Sprint("c", i), Name: groupNames[i], Detail: "38 games", Total: 38}
	}
	view.Group, view.Look = at, gamescene.LookOf(gamescene.Waterfall, gamescene.Grid)
	view.Place = view.Follow(Place{Level: OnGroups})
	return view
}

func (v View) level(level Level) View { v.Place.Level = level; return v }

// turned is the view after another category came in the place of this one.
func (v View) turned(at int, change func(*State)) View {
	state := *v.State
	state.Group = at
	if change != nil {
		change(&state)
	}
	v.State = &state
	return v
}

func TestGroupChangesMatchAFullPage(t *testing.T) {
	view := groupView(t, 14, 0, 38)
	loading := func(s *State) { s.Loading = true; s.Rows[Games] = nil }
	failed := view.turned(3, func(s *State) { s.Failed = true; s.Rows[Games] = nil })
	failed.Notice = "Cannot reach the games service"
	third := view.turned(3, nil)
	steps := []View{view, view.turned(1, loading), view.turned(1, nil), view.turned(2, nil), view.turned(13, nil), view.turned(12, nil),
		view.turned(3, loading), failed, third, view.header(true, NoButton), view.header(true, AtSettings), third,
		third.level(InGames), third.level(InGames).on(20), third.level(InGames).on(20).level(OnGroups), third, view.turned(3, func(s *State) { s.Rows[Games] = s.Rows[Games][:4] })}
	follows(t, steps, func(before, after View) int {
		if before.over() != after.over() {
			return wholePage
		}
		return wholePage * 7 / 10 // the scene beside the text and the space between the parts stay
	})
	single := groupView(t, 1, 0, 9)
	follows(t, []View{single, single.level(InGames), single.level(InGames).on(8), single}, func(View, View) int { return wholePage })
}

func TestLateArtBelowTheNames(t *testing.T) {
	full := groupView(t, 5, 1, 38)
	tiles := full.Tiles
	bare := full
	bare.Tiles = map[string]*Tile{}
	s, dst := newScreen(t)
	s.Draw(dst, bare)
	for _, i := range []int{0, 1, 6, 8, 13, 30} {
		key := fmt.Sprint("g", i)
		bare.Tiles[key] = tiles[key]
		old := clone(dst)
		regions := s.DrawArt(dst, bare, key)
		if n := strays(old, dst, regions); n > 0 {
			t.Errorf("tile %d changes %d pixels outside its regions", i, n)
		}
		same(t, s, dst, bare, fmt.Sprint("tile ", i))
	}
}

// The selected name is always whole on screen, with the next one beside it.
func TestNamesShowTheNextOne(t *testing.T) {
	s, _ := newScreen(t)
	for at := range groupNames {
		view := groupView(t, len(groupNames), at, 3)
		shown, before, after := s.groupNames(&view)
		has := func(i int) bool { return slices.ContainsFunc(shown, func(n groupName) bool { return n.index == i }) }
		if !has(at) || !has(min(at+1, len(groupNames)-1)) {
			t.Errorf("category %d: shown are %v", at, shown)
		}
		if before == has(0) || after == has(len(groupNames)-1) {
			t.Errorf("category %d: arrows %v %v", at, before, after)
		}
		for i, name := range shown {
			if name.area.Max.X > theme.GameGroupRight || i > 0 && name.area.Min.X != shown[i-1].area.Max.X+theme.GameGroupGap {
				t.Errorf("category %d: %v", at, shown)
			}
		}
	}
}

func TestGroupPlaces(t *testing.T) {
	view := groupView(t, 3, 0, 0)
	if place := view.Follow(Place{Level: InGames}); place.Level != OnGroups || view.Index(place) != 0 {
		t.Error("an empty category has no games to stand on:", place)
	}
	view = groupView(t, 3, 0, 20)
	place := view.Select(Place{}, 16)
	place.Level = OnGroups
	smaller := view.turned(0, func(s *State) { s.Rows[Games] = s.Rows[Games][:5] })
	if at := smaller.Follow(place).At(Games); at != 4 {
		t.Error("the game went away, place", at)
	}
	if keys := groupHints(&view); !slices.Contains(keys, hints.Hint{Key: "Back", Action: "Consoles"}) {
		t.Error(keys)
	}
}

func TestNumber(t *testing.T) {
	for count, want := range map[int]string{0: "0", 48: "48", 999: "999", 1000: "1,000", 2824: "2,824", 1234567: "1,234,567"} {
		if got := Number(count); got != want {
			t.Error(got, want)
		}
	}
}

func BenchmarkCategory(b *testing.B) {
	view := groupView(b, 14, 1, 38)
	benchmarkChange(b, view, view.turned(2, nil))
}

func BenchmarkCategoryToGames(b *testing.B) {
	view := groupView(b, 14, 1, 38)
	benchmarkChange(b, view, view.level(InGames))
}
