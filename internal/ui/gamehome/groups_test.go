package gamehome

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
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
	surprise := view.level(OnSurprise)
	looking := surprise
	looking.Notice = "Looking for a game"
	follows(t, []View{view, surprise, looking, surprise, surprise.header(true, NoButton), surprise, view}, func(View, View) int { return wholePage / 2 })
	single := groupView(t, 1, 0, 9)
	follows(t, []View{single, single.level(InGames), single.level(InGames).on(8), single.level(OnSurprise), single}, func(View, View) int { return wholePage })
}

func TestLetterMatchesAFullPage(t *testing.T) {
	view := groupView(t, 14, 0, 100).level(InGames)
	letter := func(v View, letter string) View { v.Letter = letter; return v }
	steps := []View{view.on(3), letter(view.on(40), "B"), letter(view.on(41), "B"), letter(view.on(80), "W"), view.on(80), letter(view.on(1), "#"), view.level(OnGroups)}
	follows(t, steps, func(View, View) int { return wholePage * 5 / 4 }) // the text, the tiles and the letter are regions of their own
}

// The scene moves behind the letter and must not cover it, on any console.
func TestSceneStaysBehindTheLetter(t *testing.T) {
	s, dst := newScreen(t)
	for place := range gamescene.Places {
		view := groupView(t, 14, 0, 9).level(InGames)
		view.Letter = "B"
		view.Rows[Games][0].Look = gamescene.LookOf(place, gamescene.Grid)
		view.Rows[Games][0].Art = ""
		s.Draw(dst, view)
		still := clone(dst)
		for range 80 {
			view.Now = view.Now.Add(theme.EventFrame)
			if _, page := s.Advance(dst, view.Now); page {
				s.Draw(dst, view)
			}
		}
		if changed(still, dst, letterArea.Inset(theme.GameLetterRadius)) {
			t.Error("the scene covers the letter at", place)
		}
	}
}

func TestNextLetter(t *testing.T) {
	var state State
	for i, title := range []string{"3 Hills", "Amber", "Apple", "Brook", "brass", "Bus", "Élan", "Zed", "Zoo"} {
		state.Rows[Games] = append(state.Rows[Games], Item{Key: string(rune('a' + i)), Title: title})
	}
	state.Rows[Games] = append(state.Rows[Games], Item{Key: MoreKey, Title: "Loading more games"})
	for _, test := range []struct {
		at     int
		down   bool
		to     int
		letter string
	}{{0, true, 1, "A"}, {1, true, 3, "B"}, {2, true, 3, "B"}, {4, true, 6, "É"}, {7, true, 8, "Z"}, {8, true, 8, "Z"}, {9, true, 8, "Z"},
		{8, false, 7, "Z"}, {7, false, 6, "É"}, {6, false, 3, "B"}, {5, false, 3, "B"}, {1, false, 0, "#"}, {0, false, 0, "#"}} {
		place, letter := state.NextLetter(state.Select(Place{}, test.at+1), test.down)
		if place.At(Games) != test.to || letter != test.letter {
			t.Errorf("%+v: %d %q", test, place.At(Games), letter)
		}
	}
	if state.ByLetter() {
		t.Error("nine games go by row")
	}
	if state.Total = 71; !state.ByLetter() {
		t.Error("71 games go by letter, also while they load")
	}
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
	one := view.turned(0, func(s *State) { s.Groups = slices.Clone(s.Groups); s.Groups[0].Total = 1 })
	if !view.Surprises() || one.Surprises() {
		t.Error("one game is no surprise")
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

// Parts without games can leave a long console with only the tile that loads more.
func TestNoLettersWithoutGames(t *testing.T) {
	s := &State{Total: 900, More: true}
	s.Rows[Games] = []Item{{Key: MoreKey, Title: "More games"}}
	p := s.Follow(Place{})
	if s.ByLetter() {
		t.Error("goes by letter")
	}
	for _, down := range []bool{true, false} {
		if next, letter := s.NextLetter(p, down); next != p || letter != "" {
			t.Error(next, letter)
		}
	}
}

// A moving scene never paints over the categories, also right of the text.
func TestSceneLeavesTheCategoriesAlone(t *testing.T) {
	view := groupView(t, 14, 0, 38)
	view.Animated = true
	s, dst := newScreen(t)
	s.Draw(dst, view)
	names := func() []byte {
		var pix []byte
		for y := namesArea().Min.Y; y < namesArea().Max.Y; y++ {
			pix = append(pix, dst.Pix[dst.PixOffset(namesArea().Min.X, y):dst.PixOffset(namesArea().Max.X, y)]...)
		}
		return pix
	}
	before, now := names(), view.Now
	for i := range 200 {
		now = now.Add(theme.EventFrame)
		s.Advance(dst, now)
		if !bytes.Equal(before, names()) {
			t.Fatal("the scene painted over the categories in frame", i)
		}
	}
}

// A message beside the button for a random game is complete, also a long one.
func TestLongMessageBesideTheButton(t *testing.T) {
	s, got := newScreen(t)
	_, want := newScreen(t)
	view := groupView(t, 14, 0, 38)
	if !view.Surprises() {
		t.Fatal("no button")
	}
	button := s.surpriseArea()
	left := button.Max.X + theme.GameQuietGap
	line := image.Rect(left, button.Min.Y, theme.Left+theme.EventTextWidth, button.Max.Y)
	for message, size := range map[string]int{
		"Cannot reach the games service":            theme.SummarySize,
		"Invalid reply from the games service":      theme.MinText,
		"The games service does not offer this yet": theme.MinText,
	} {
		view.Notice = message
		s.Draw(got, view)
		view.Notice = " "
		s.Draw(want, view)
		y := s.hero.Regular.CenteredBaseline(size, (button.Min.Y+button.Max.Y)/2, "R")
		s.hero.Regular.Draw(want, image.Pt(left, y), size, theme.EventNote, message)
		if strays(want, got, nil) != 0 || s.hero.Regular.Width(size, message) > line.Dx() {
			t.Errorf("%q is not complete", message)
		}
	}
}
