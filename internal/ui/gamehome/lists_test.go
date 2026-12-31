package gamehome

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

// listView has count games, and an item that loads more of them.
func listView(t testing.TB, row Row, count int, more bool) View {
	frame := gamescene.Page
	st := &State{}
	if row == Games {
		frame = gamescene.Grid
		st.Name, st.Total, st.Names = "Game Boy Advance", count+100, []string{"Game Boy Advance"}
	}
	view := View{State: st, Section: "Games", Settings: true, Now: start, Animated: true, Tiles: map[string]*Tile{}}
	tiles := make([]*Tile, 8)
	for i := range tiles {
		tiles[i] = tile(t, "gba", color.RGBA{R: uint8(30 * i), G: uint8(220 - 25*i), B: 120, A: 255}, image.Pt(120+10*i, 160))
	}
	for i := range count {
		item := Item{Key: fmt.Sprint("g", i), Title: fmt.Sprint("Harbor Trail ", i), Detail: "Game Boy Advance", Note: "Search: har", Action: "Open game",
			System: "gba", Look: gamescene.LookOf(gamescene.Waterfall, frame)}
		item.Look.Variant = gamescene.Variant(item.Key)
		if i%5 == 4 {
			item.Title = longName
		} else {
			item.Art = item.Key
			view.Tiles[item.Art] = tiles[i%len(tiles)]
		}
		st.Rows[row] = append(st.Rows[row], item)
	}
	if more {
		st.Rows[row] = append(st.Rows[row], Item{Key: MoreKey, Title: "More games", Action: "Load more", System: "gba", Look: gamescene.LookOf(gamescene.Waterfall, frame)})
	}
	view.Place = st.Follow(Place{})
	return view
}

func (v View) on(index int) View {
	v.Place = v.Select(v.Place, index+1)
	return v
}

func (v View) header(search bool, header Header) View {
	v.Place.Search, v.Header = search, header
	return v
}

func (v View) typing(query string, key int, status, hint string) View {
	v.Typing = &Typing{Scope: "All consoles", Query: query, Key: key, Status: status, Hint: hint}
	return v
}

// follows draws one step after the other and compares each with a full page.
func follows(t *testing.T, steps []View, limit func(before, after View) int) {
	t.Helper()
	for _, animated := range []bool{true, false} {
		s, dst := newScreen(t)
		before := steps[0]
		before.Animated = animated
		s.Draw(dst, before)
		for i, after := range steps[1:] {
			after.Animated = animated
			old := clone(dst)
			regions := s.DrawChange(dst, before, after)
			if n := strays(old, dst, regions); n > 0 {
				t.Errorf("step %d changes %d pixels outside its regions", i, n)
			}
			area := 0
			for _, r := range regions {
				area += r.Dx() * r.Dy()
			}
			if most := limit(before, after); area > most || len(regions) > theme.GameRegions-2 {
				t.Errorf("step %d draws %d pixels in %d regions, not %d", i, area, len(regions), most)
			}
			same(t, s, dst, after, fmt.Sprint("step ", i))
			before = after
		}
	}
}

const wholePage = theme.Width * theme.Height

func TestListChangesMatchAFullPage(t *testing.T) {
	view := listView(t, Games, 38, true)
	steps := []View{view, view.on(1), view.on(6), view.on(13), view.on(20), view.on(27), view.on(37), view.on(38)}
	last := steps[len(steps)-1]
	notice := last
	notice.Notice = "Loading"
	steps = append(steps, notice, last, last.on(30), last.on(23).on(16), last.on(23).on(16).on(9), view.on(2),
		view.on(2).header(true, NoButton), view.on(2).header(true, AtSettings), view.on(2).header(true, AtHome), view.on(2), view.on(3))
	follows(t, steps, func(before, after View) int {
		text, tile := heroArea(&after), theme.GameTileSize+2*ringReach
		// The text, two tiles, the scrollbar, the header and the hints.
		most := text.Dx()*text.Dy() + 2*tile*tile + 200_000
		if before.Place.first != after.Place.first {
			most += after.strip().Dx() * after.strip().Dy()
		}
		return most
	})
}

func TestSearchChangesMatchAFullPage(t *testing.T) {
	none := View{State: &State{}, Section: "Games", Settings: true, Now: start, Animated: true}
	some := listView(t, Matches, 9, true)
	one := listView(t, Matches, 1, false)
	hint := "Titles from all consoles."
	steps := []View{
		none.typing("", 0, "Matches appear as you type", hint), none.typing("", 1, "Matches appear as you type", hint),
		none.typing("h", 1, "Searching", hint), some.typing("h", 1, "", ""), some.typing("h", 11, "", ""), some.on(0), some.on(1), some.on(6), some.on(9),
		some.on(1).typing("h", 11, "", ""), some.typing("h", 11, "", "").header(false, AtSettings), some.typing("h", 11, "", "").header(false, AtHome),
		some.typing("h", 11, "", ""), one.typing("ha", 12, "", ""), one.on(0), one.typing("ha", 12, "", ""),
		none.typing("a very long query that does not fit in the field of the search page at all", 12, "No games match “"+longName+longName+"”", "Try fewer letters."),
		none.typing("", 0, "Matches appear as you type", hint), none.typing("q", 5, "Could not load results", "Check the connection, then choose Search to retry."),
	}
	follows(t, steps, func(before, after View) int {
		switch {
		case (before.Typing == nil) != (after.Typing == nil):
			return wholePage
		case after.Typing != nil && before.State == after.State && before.Typing.Status == after.Typing.Status:
			return 200_000 // the field, two keys and the hints
		}
		return wholePage / 2
	})
}

func TestLateArtInListsAndSearch(t *testing.T) {
	grid, matches := listView(t, Games, 30, false).on(8), listView(t, Matches, 9, false)
	for name, view := range map[string]View{"grid": grid, "matches": matches.on(2), "typing": matches.typing("har", 3, "", "")} {
		all := view.Tiles
		view.Tiles = map[string]*Tile{}
		s, dst := newScreen(t)
		s.Draw(dst, view)
		for _, art := range []string{"g8", "g2", "g0", "g25"} {
			if all[art] == nil {
				continue
			}
			view.Tiles[art] = all[art]
			old := clone(dst)
			if n := strays(old, dst, s.DrawArt(dst, view, art)); n > 0 {
				t.Errorf("%s: %s changes %d pixels outside its regions", name, art, n)
			}
			same(t, s, dst, view, name+" "+art)
		}
	}
}

func TestStep(t *testing.T) {
	st := listView(t, Games, 17, false).State
	for _, step := range []struct {
		from int
		key  input.Kind
		to   int
	}{
		{0, input.Left, 0}, {0, input.Up, 0}, {0, input.Right, 1}, {6, input.Right, 6}, {7, input.Left, 7}, {3, input.Down, 10},
		{9, input.Down, 16}, {13, input.Down, 16}, {16, input.Down, 16}, {16, input.Right, 16}, {16, input.Up, 9},
	} {
		if to := st.Step(step.from+1, step.key) - 1; to != step.to {
			t.Errorf("key %v from %d leads to %d, not %d", step.key, step.from, to, step.to)
		}
	}
}

// The list keeps the game when it changes, and the nearest one when that is gone.
func TestListFollowsItsGame(t *testing.T) {
	view := listView(t, Games, 60, false).on(40)
	fewer := *view.State
	fewer.Rows[Games] = slices.Delete(slices.Clone(view.Rows[Games]), 10, 12)
	p := fewer.Follow(view.Place)
	if fewer.Selected(p).Key != "g40" || p.at[Games] != 38 || p.first > 5 || p.first < 4 {
		t.Error("the game moved to", p)
	}
	fewer.Rows[Games] = view.Rows[Games][:20]
	if p = fewer.Follow(view.Place); p.at[Games] != 19 || p.first != 1 {
		t.Error("a shorter list selects", p)
	}
	// The first of the new games takes the place of the item that loaded them.
	short, long := listView(t, Games, 10, true).on(10), listView(t, Games, 20, true)
	if p = long.Follow(short.Place); long.Selected(p).Key != "g10" {
		t.Error("after more games:", long.Selected(p).Key)
	}
}

func TestNear(t *testing.T) {
	collect := func(v View) (list []int) {
		v.Near(v.Place, func(index int, item *Item) bool {
			if &v.Rows[v.row()][index-1] != item {
				t.Fatal("the item is not the one of the entry")
			}
			list = append(list, index-1)
			return true
		})
		return list
	}
	view := listView(t, Games, 100, false)
	list := collect(view.on(37).on(45)) // line 6, with line 5 above it
	if !slices.Equal(list[:7], []int{45, 46, 44, 47, 43, 48, 42}) || !slices.Contains(list[7:14], 38) {
		t.Error("the closest are", list)
	}
	low, high := slices.Min(list), slices.Max(list)
	slices.Sort(list)
	if low != 21 || high != 62 || len(list) != 42 || len(slices.Compact(list)) != 42 || len(list) > theme.GameTiles {
		t.Error("the reach is", low, high, len(list))
	}
	if list = collect(view.on(0)); len(list) != 28 {
		t.Error("at the top it is", len(list))
	}
	matches := listView(t, Matches, 100, false)
	if list = collect(matches.on(50)); list[0] != 50 || len(list) != 2*theme.GameReach-1 {
		t.Error("in a row it is", list)
	}
}

func TestCounts(t *testing.T) {
	for _, c := range []struct {
		row   Row
		count int
		more  bool
		at    int
		want  string
	}{
		{Games, 214, false, 38, "Game Boy Advance, 39 of 214"}, {Games, 60, true, 38, "Game Boy Advance, 39 of 160"},
		{Games, 60, true, 60, "Game Boy Advance, 60 of 160 loaded"}, {Games, 1, false, 0, "Game Boy Advance, 1 of 1"},
		{Matches, 60, true, 3, "Match 4"}, {Matches, 9, false, 3, "Match 4 of 9"}, {Matches, 60, true, 60, "60 matches loaded"}, {Matches, 1, false, 0, "Match 1 of 1"},
	} {
		view := listView(t, c.row, c.count, c.more).on(c.at)
		if got := view.meta(); got != c.want {
			t.Errorf("%q, not %q", got, c.want)
		}
	}
	for want, view := range map[string]View{"1 match": listView(t, Matches, 1, false), "9 matches": listView(t, Matches, 9, false), "More than 9 matches": listView(t, Matches, 9, true)} {
		if view.Found() != want {
			t.Errorf("%q, not %q", view.Found(), want)
		}
	}
}

func TestLongTextsInLists(t *testing.T) {
	long := listView(t, Games, 20, false).on(4)
	long.Name, long.Notice = longName+longName, longName+longName
	word := listView(t, Games, 20, false)
	word.Rows[Games][0].Title = "Supercalifragilisticexpialidociousandmuchmore and more"
	typing := listView(t, Matches, 3, false).typing(longName+longName+longName, 0, "", "")
	typing.Typing.Scope = longName + longName
	for name, v := range map[string]View{"list": long, "word": word, "search": typing} {
		s, dst := newScreen(t)
		s.Draw(dst, v)
		bare := clone(dst)
		s.stage.Paint(dst, tv)
		s.stage.Paint(bare, tv)
		s.drawHero(dst, &v)
		if n := strays(bare, dst, []image.Rectangle{heroArea(&v)}); n > 0 {
			t.Errorf("%s: %d pixels outside the area", name, n)
		}
	}
	// A title and a notice must end above the tiles.
	s, _ := newScreen(t)
	for _, option := range theme.GameListTitles {
		lead := max(option.Line, option.Size)
		if end := theme.EventMetaY + theme.EventTitleLead + option.Size + (option.Lines-1)*lead + theme.GameGridNote + theme.MinText/3; end > theme.GameGridTop-ringReach {
			t.Errorf("size %d ends at %d", option.Size, end)
		}
	}
	if width := s.hero.Regular.Width(theme.MinText, hero.Fit(s.hero.Regular, theme.MinText, 100, longName)); width > 100 {
		t.Error("a line is too wide", width)
	}
}

func TestListHints(t *testing.T) {
	names := func(v View) (list string) {
		for _, hint := range keys(&v) {
			list += hint.Key + "=" + hint.Action + " "
		}
		return list
	}
	list, matches := listView(t, Games, 20, true), listView(t, Matches, 3, true)
	empty := View{State: &State{Name: "Game Boy"}}
	empty.Rows[Choices] = []Item{{Key: "empty", Title: "No games yet"}}
	for _, c := range []struct {
		view View
		want string
	}{
		{list, "Arrows=Browse Up=Search OK=Open Back=Return "}, {list.on(9), "Arrows=Browse Hold Down=Next letter OK=Open Back=Return "},
		{list.on(20), "Arrows=Browse OK=Load more Back=Return "}, {empty, "Up=Search Back=Return "},
		{listView(t, Games, 1, false), "Up=Search OK=Open Back=Return "},
		{matches, "Left and Right=Browse Up=Keyboard OK=Open Back=Return "},
		{matches.typing("h", 0, "", ""), "OK=Choose key Down=Matches Back=Return "},
		{View{State: &State{}}.typing("h", 0, "", ""), "OK=Choose key Back=Return "},
	} {
		if got := names(c.view); got != c.want {
			t.Errorf("%q, not %q", got, c.want)
		}
	}
}

// The scene of a list and of a match follows as fast as that of a console.
func TestSceneFollowsInLists(t *testing.T) {
	for _, animated := range []bool{true, false} {
		for _, row := range []Row{Games, Matches} {
			r := newRemote(t, animated)
			before := r.view
			r.view, r.row = listView(t, row, 40, false), row
			r.view.Animated = animated
			r.DrawChange(r.dst, before, r.view)
			for i, at := range []int{1, 2, 9, 16, 23, 24, 3} {
				r.press(at)
				r.run(time.Duration(40+35*i) * time.Millisecond)
			}
			r.press(12)
			r.inTime(fmt.Sprint("row ", row, ", animated ", animated))
		}
	}
}

func TestKeysLieInTheirArea(t *testing.T) {
	view := listView(t, Matches, 3, false).typing("", 0, "", "")
	area := heroArea(&view)
	for i := range searchkeys.Count {
		if key := searchkeys.Rect(i, theme.GameKeyTop); !key.In(area) || key.Overlaps(fieldArea()) {
			t.Errorf("key %q lies at %v", searchkeys.Key(i), key)
		}
	}
}

func BenchmarkListFocus(b *testing.B) {
	view := listView(b, Games, 3600, false).on(1800)
	benchmarkChange(b, view, view.on(1801))
}

func BenchmarkListRow(b *testing.B) {
	view := listView(b, Games, 3600, false).on(1800)
	benchmarkChange(b, view, view.on(1814))
}

func BenchmarkListPage(b *testing.B) {
	view := listView(b, Games, 3600, false).on(1800)
	s, dst := newScreen(b)
	for b.Loop() {
		s.Draw(dst, view)
	}
}

func BenchmarkSearchKey(b *testing.B) {
	view := listView(b, Matches, 60, true)
	benchmarkChange(b, view.typing("har", 3, "", ""), view.typing("har", 4, "", ""))
}

// A part that arrives, or its tile, must end up the same as a full page.
func TestGrowingListMatchesAFullPage(t *testing.T) {
	grown := func(view View, count int, tile, more bool) View {
		next := listView(t, view.row(), count, tile)
		next.State.Total, next.State.More, next.Tiles = view.Total, more, view.Tiles
		next.Place = next.Follow(view.Place)
		return next
	}
	for _, row := range []Row{Games, Matches} {
		for _, at := range []int{0, 9, 17, 24} {
			for _, size := range []int{14, 25, 28} {
				if at >= size {
					continue
				}
				steps := []View{listView(t, row, size, false).on(at)}
				steps[0].State.More = true
				steps = append(steps, grown(steps[0], size, true, true))
				steps = append(steps, grown(steps[1], size+12, false, false))
				s, dst := newScreen(t)
				s.Draw(dst, steps[0])
				for i, after := range steps[1:] {
					old := image.NewRGBA(dst.Rect)
					copy(old.Pix, dst.Pix)
					regions := s.Grow(dst, steps[i], after)
					if len(regions) > theme.GameRegions && regions[0] != dst.Rect {
						t.Logf("row %d, %d of %d: %d regions", row, at, size, len(regions))
					}
					full := image.NewRGBA(dst.Rect)
					s.Draw(full, after)
					for y := range theme.Height {
						for x := range theme.Width {
							inside := false
							for _, r := range regions {
								inside = inside || image.Pt(x, y).In(r)
							}
							if dst.RGBAAt(x, y) != full.RGBAAt(x, y) || !inside && dst.RGBAAt(x, y) != old.RGBAAt(x, y) {
								t.Fatalf("row %d, %d of %d, step %d: differs at %d,%d", row, at, size, i, x, y)
							}
						}
					}
				}
			}
		}
	}
}

func TestNearEndOnAShortLine(t *testing.T) {
	for _, c := range []struct {
		count, part, at int
		want            bool
	}{{13, 10, 7, true}, {13, 10, 6, false}, {13, 10, 10, true}, {20, 10, 7, false}, {6, 3, 0, true}, {9, 6, 0, false}} {
		view := listView(t, Games, c.count, false).on(c.at)
		view.State.Part = c.part
		if view.NearEnd(view.Place) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

// The matches on screen stay where they are when others join them, until the
// selection leaves them.
func TestMatchesStayWhenOthersArrive(t *testing.T) {
	first := func(v View) int { at, _ := v.window(); return at }
	arrive := func(v View, count int, more bool) View {
		next := listView(t, Matches, count, more)
		next.Place = next.Hold(next.Follow(v.Place), v.State, v.Place)
		return next
	}
	few := listView(t, Matches, 10, false).on(9)
	loading := arrive(few, 10, true)
	more := arrive(loading, 20, false)
	if first(few) != 3 || first(loading) != 3 || first(more) != 3 {
		t.Fatal("the matches move:", first(few), first(loading), first(more))
	}
	if left := more.on(5); first(left) != 3 {
		t.Error("moves to", first(left))
	}
	if beyond := more.on(10); first(beyond) != 7 {
		t.Error("shows", first(beyond))
	}
	if back := more.on(10).on(9); first(back) != 6 {
		t.Error("still held at", first(back))
	}
	if middle := arrive(listView(t, Matches, 10, false).on(3), 20, false); middle.Place.held != 0 {
		t.Error("held for nothing")
	}
}
