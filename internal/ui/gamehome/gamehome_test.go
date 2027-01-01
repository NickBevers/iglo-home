package gamehome

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

var (
	start    = time.Date(2026, 12, 30, 20, 15, 0, 0, time.UTC)
	tv       = image.Rect(0, 0, theme.Width, theme.Height)
	systems  = []string{"gb", "gbc", "gba", "n64", "gc", "nds", "3ds", "snes", "nes", "fds", "else"}
	longName = strings.Repeat("The Drift Garden and the Long Way Home ", 6)
)

func look(system string) gamescene.Look {
	return gamescene.LookOf(gamescene.PlaceOf(system), gamescene.Page)
}

// box is made up box art in one colour.
func box(ink color.Color, size image.Point) []byte {
	art := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(art, art.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, art); err != nil {
		panic(err)
	}
	return data.Bytes()
}

func tile(t testing.TB, system string, ink color.Color, size image.Point) *Tile {
	t.Helper()
	made, err := NewTile(system, bytes.NewReader(box(ink, size)))
	if err != nil {
		t.Fatal(err)
	}
	return made
}

// testView has nine games, some without art, and every console.
func testView(t testing.TB) View {
	st := &State{}
	view := View{State: st, Section: "Games", Settings: true, Now: start, Animated: true, Tiles: map[string]*Tile{}}
	for i := range 9 {
		system := systems[i%len(systems)]
		item := Item{Key: fmt.Sprint("game", i), Title: fmt.Sprint("Harbor Trail ", i), Detail: "Game Boy", Note: "Main save", Action: "Choose where to start", System: system, Look: look(system)}
		if i%3 != 2 {
			item.Art = item.Key
			view.Tiles[item.Art] = tile(t, system, color.RGBA{R: uint8(40 * i), G: 180, B: uint8(250 - 25*i), A: 255}, image.Pt(100+i*20, 160))
		}
		st.Rows[Recent] = append(st.Rows[Recent], item)
	}
	st.Rows[Recent][0].Save = "Main save"
	st.Rows[Recent][1].Save, st.Rows[Recent][1].EventSave = "Event save", true
	st.Rows[Recent][5].Title, st.Rows[Recent][5].Save = longName, "Main save"
	for _, system := range systems {
		st.Rows[Consoles] = append(st.Rows[Consoles], Item{Key: system, Title: "Console " + system, Detail: "48 games", Action: "Browse games", System: system, Look: look(system)})
	}
	view.Place = st.Follow(Place{})
	return view
}

func (v View) at(row Row, i int) View {
	v.Place.row = row
	v.Place.at[row], v.Place.keys[row] = i, v.Rows[row][i].Key
	return v
}

func newScreen(t testing.TB) (*Screen, *image.RGBA) {
	t.Helper()
	s, err := New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	return s, image.NewRGBA(tv)
}

// strays counts the pixels that changed outside the regions.
func strays(before, after *image.RGBA, regions []image.Rectangle) (count int) {
	for y := range theme.Height {
		a, b := before.Pix[y*before.Stride:][:before.Stride], after.Pix[y*after.Stride:][:after.Stride]
		if bytes.Equal(a, b) {
			continue
		}
		for x := range theme.Width {
			inside := [4]byte(a[4*x:]) == [4]byte(b[4*x:])
			for _, r := range regions {
				inside = inside || image.Pt(x, y).In(r)
			}
			if !inside {
				count++
			}
		}
	}
	return count
}

func changed(before, after *image.RGBA, area image.Rectangle) bool {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		from, to := before.PixOffset(area.Min.X, y), before.PixOffset(area.Max.X, y)
		if !bytes.Equal(before.Pix[from:to], after.Pix[from:to]) {
			return true
		}
	}
	return false
}

func clone(frame *image.RGBA) *image.RGBA {
	again := image.NewRGBA(frame.Rect)
	copy(again.Pix, frame.Pix)
	return again
}

func same(t *testing.T, s *Screen, dst *image.RGBA, view View, when string) {
	t.Helper()
	full := image.NewRGBA(tv)
	s.Draw(full, view)
	if n := strays(full, dst, nil); n > 0 {
		t.Errorf("%s: the screen differs from a full page in %d pixels", when, n)
	}
}

// A change must end up the same as a full page, and report all it touched.
func TestChangesMatchAFullPage(t *testing.T) {
	view := testView(t)
	search := func(v View, on bool, header Header) View { v.Place.Search, v.Header = on, header; return v }
	steps := []View{view}
	for i := range view.Rows[Recent] {
		steps = append(steps, view.at(Recent, i))
	}
	last := steps[len(steps)-1]
	steps = append(steps, view.at(Recent, 1), view.at(Recent, 0), search(view, true, NoButton), search(view, true, AtSettings), search(view, true, AtHome), search(view, false, NoButton))
	for i := range view.Rows[Consoles] {
		steps = append(steps, last.at(Consoles, i))
	}
	steps = append(steps, search(view.at(Consoles, 6), true, NoButton), view.at(Consoles, 6), view)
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
			if len(regions) > theme.GameRegions-2 {
				t.Errorf("step %d has %d regions", i, len(regions))
			}
			if before.row() == after.row() {
				area := 0
				for _, r := range regions {
					area += r.Dx() * r.Dy()
				}
				if area > theme.Width*theme.Height/2 {
					t.Errorf("step %d draws %d pixels", i, area)
				}
			}
			same(t, s, dst, after, fmt.Sprint("step ", i))
			before = after
		}
	}
}

func TestLateArt(t *testing.T) {
	full := testView(t)
	view := full
	view.Tiles = map[string]*Tile{}
	s, dst := newScreen(t)
	s.Draw(dst, view)
	for art, count := range map[string]int{"game0": 3, "game4": 1, "game7": 0} {
		view.Tiles[art] = full.Tiles[art]
		old := clone(dst)
		regions := s.DrawArt(dst, view, art)
		if len(regions) != count || strays(old, dst, regions) > 0 {
			t.Errorf("%s: %d regions, want %d", art, len(regions), count)
		}
		same(t, s, dst, view, art)
	}
	if view.accent() == color.RGBA(look("gb").Palette[theme.GameAccent]) {
		t.Error("the accent did not follow the art")
	}
}

// Both saves of a game show the same box art. Grey art keeps the colours.
func TestLateArtOfBothSaves(t *testing.T) {
	for _, ink := range []color.Color{color.Gray{Y: 200}, color.RGBA{R: 220, G: 30, B: 30, A: 255}} {
		view := testView(t)
		for i := range 2 {
			view.Rows[Recent][i].Art = "both"
		}
		for at := range 3 {
			view := view.at(Recent, at)
			view.Tiles = map[string]*Tile{}
			s, dst := newScreen(t)
			s.Draw(dst, view)
			view.Tiles["both"] = tile(t, "gb", ink, image.Pt(160, 160))
			old := clone(dst)
			regions := s.DrawArt(dst, view, "both")
			if n := strays(old, dst, regions); n > 0 || len(regions) > theme.GameRegions {
				t.Errorf("game %d: %d pixels outside %d regions", at, n, len(regions))
			}
			same(t, s, dst, view, fmt.Sprint("game ", at))
		}
	}
}

func TestWideTextLeavesNothingBehind(t *testing.T) {
	view := testView(t)
	view.Rows[Recent][0].Title, view.Rows[Recent][1].Title = "Super II Shaq", "Gift"
	s, dst := newScreen(t)
	s.Draw(dst, view)
	next := view.at(Recent, 1)
	s.DrawChange(dst, view, next)
	same(t, s, dst, next, "after a wide title")
	next.Now = time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	s.Draw(dst, next)
	next.Now = next.Now.Add(time.Minute)
	s.DrawTime(dst, next.Now)
	same(t, s, dst, next, "a minute after midnight")
}

// The scene moves and changes without touching text, tiles or the header.
func TestSceneStaysClearOfThePage(t *testing.T) {
	for _, row := range []Row{Recent, Consoles} {
		s, dst := newScreen(t)
		view := testView(t).at(row, 0)
		s.Draw(dst, view)
		next := view.at(row, 3)
		s.DrawChange(dst, view, next)
		began, moved := false, 0
		for tick := range 60 {
			next.Now = next.Now.Add(theme.EventFrame)
			old := clone(dst)
			regions, page := s.Advance(dst, next.Now)
			if page {
				began = true
				s.Draw(dst, next)
				continue
			}
			if strays(old, dst, regions) > 0 || len(regions) > theme.GameRegions {
				t.Fatalf("tick %d leaves its %d regions", tick, len(regions))
			}
			moved += len(regions)
			for _, quiet := range []image.Rectangle{heroArea(&next), next.strip(), headerArea()} {
				if changed(old, dst, quiet) {
					t.Fatalf("tick %d moves behind %v", tick, quiet)
				}
			}
			if tick%10 == 0 {
				same(t, s, dst, next, fmt.Sprint("tick ", tick))
			}
			time.Sleep(time.Millisecond) // the painter works beside the page
		}
		if !began || moved == 0 || s.stage.Changing() {
			t.Errorf("row %d: began %v, %d regions, still changing %v", row, began, moved, s.stage.Changing())
		}
	}
}

// Without animation the scene follows once, when the selection rests, and it is
// never painted while a key is handled.
func TestSceneWithoutAnimation(t *testing.T) {
	s, dst := newScreen(t)
	view := testView(t).at(Consoles, 0)
	view.Animated = false
	s.Draw(dst, view)
	if s.Waiting() {
		t.Error("waits though nothing changed")
	}
	for i := 1; i < 5; i++ {
		next := view.at(Consoles, i)
		next.Now = view.Now.Add(100 * time.Millisecond)
		s.DrawChange(dst, view, next)
		if regions, page := s.Advance(dst, next.Now.Add(theme.GameChangeFrame)); page || len(regions) > 0 {
			t.Fatal("a held key changed the scene")
		}
		view = next
	}
	pages, now := 0, view.Now
	for range 20 {
		now = now.Add(theme.EventFrame)
		regions, page := s.Advance(dst, now)
		if len(regions) > 0 {
			t.Fatal("something moves")
		}
		if page {
			if pages++; now.Sub(view.Now) < theme.GameRest {
				t.Error("the scene did not wait")
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pages != 1 || s.Waiting() {
		t.Error(pages, "new scenes, waiting", s.Waiting())
	}
	// A clock that jumps back may delay the scene but not stop it.
	next := view.at(Consoles, 0)
	s.DrawChange(dst, view, next)
	now = view.Now.Add(-time.Hour)
	for range 10 {
		now = now.Add(theme.EventFrame)
		s.Advance(dst, now)
		time.Sleep(time.Millisecond)
	}
	if s.Waiting() {
		t.Error("the clock stopped the scene")
	}
}

// remote plays the loop of the catalogue with a clock of its own.
type remote struct {
	*Screen
	t        *testing.T
	dst      *image.RGBA
	view     View
	tick     time.Time // the next one
	pressed  time.Time
	began    time.Duration // from the last key to the first and the last of its scene
	complete time.Duration
	pages    int
	row      Row
	painter  func()    // holds the work until its time has passed
	painted  time.Time // when the scene that it works on is ready
}

// A still takes longer here than on the TV. Only the page asks for one.
const stillTime = 30 * time.Millisecond

func newRemote(t *testing.T, animated bool) *remote {
	s, dst := newScreen(t)
	view := testView(t).at(Consoles, 0)
	view.Animated = animated
	r := &remote{Screen: s, t: t, dst: dst, view: view, tick: view.Now.Add(theme.EventFrame), pressed: view.Now, row: Consoles}
	s.stage.Stills.Beside = func(work func()) { r.painter, r.painted = work, r.view.Now.Add(stillTime) }
	s.Draw(dst, view)
	return r
}

func (r *remote) press(at int) {
	before := r.view
	if r.row == Consoles {
		r.view = r.view.at(Consoles, at)
	} else {
		r.view = r.view.on(at)
	}
	r.pressed, r.began, r.complete = r.view.Now, 0, 0
	r.painted = r.view.Now.Add(stillTime) // at worst the painter begins anew
	r.DrawChange(r.dst, before, r.view)
}

// run lets the time pass until a moment after the last key.
func (r *remote) run(until time.Duration) {
	r.t.Helper()
	want := r.view.lookOf(r.view.selected())
	for end := r.pressed.Add(until); !r.tick.After(end); {
		r.view.Now = r.tick
		if work := r.painter; work != nil && !r.painted.After(r.tick) {
			r.painter = nil
			work()
		}
		waiting := r.Waiting()
		_, page := r.Advance(r.dst, r.tick)
		if page {
			r.pages++
			r.Draw(r.dst, r.view)
			r.began = r.tick.Sub(r.pressed)
		}
		if waiting && !r.Waiting() {
			r.complete = r.tick.Sub(r.pressed)
		}
		if waiting && !r.stage.Changing() && r.stage.Look() != want && r.pages > 0 && page {
			r.t.Fatal("a scene that nobody wants is complete")
		}
		frame := theme.EventFrame
		if r.Waiting() {
			frame = theme.GameChangeFrame
		}
		r.tick = r.tick.Add(frame)
	}
	r.view.Now = r.pressed.Add(until)
}

func (r *remote) inTime(when string) {
	r.t.Helper()
	r.run(600 * time.Millisecond)
	if r.began == 0 || r.began > 100*time.Millisecond || r.complete == 0 || r.complete > 450*time.Millisecond {
		r.t.Errorf("%s: the scene begins after %v and is complete after %v", when, r.began, r.complete)
	}
	if r.stage.Look() != r.view.lookOf(r.view.selected()) {
		r.t.Errorf("%s: another scene stays", when)
	}
	same(r.t, r.Screen, r.dst, r.view, when)
}

func TestSceneFollowsTheRemote(t *testing.T) {
	for _, animated := range []bool{true, false} {
		for name, play := range map[string]func(r *remote){
			"taps": func(r *remote) {
				for i := 1; i <= 5; i++ {
					r.press(i % 5)
					r.run(100 * time.Millisecond)
				}
				r.press(1)
			},
			"a tap during the change": func(r *remote) {
				r.press(1)
				r.run(250 * time.Millisecond)
				r.press(2)
			},
			"there and back": func(r *remote) {
				for i := range 9 {
					r.press(1 - i%2)
					r.run(time.Duration(60+20*i) * time.Millisecond)
				}
				r.press(0)
				r.run(150 * time.Millisecond)
				r.press(1)
			},
			"a held arrow": func(r *remote) {
				for i := range 40 {
					r.press(i % 5)
					r.run(50 * time.Millisecond)
				}
				if r.pages > 0 {
					r.t.Error("the scene changed while the arrow was down")
				}
				r.press(3)
			},
			"the clock goes back": func(r *remote) {
				r.press(4)
				r.run(100 * time.Millisecond)
				r.tick, r.view.Now, r.painted = r.tick.Add(-time.Hour), r.view.Now.Add(-time.Hour), r.painted.Add(-time.Hour)
				r.press(2)
			},
			"the clock goes on": func(r *remote) {
				r.press(4)
				r.run(200 * time.Millisecond)
				r.tick, r.view.Now = r.tick.Add(time.Hour), r.view.Now.Add(time.Hour)
				r.press(2)
			},
		} {
			for shift := range 4 { // the key falls anywhere between two ticks
				r := newRemote(t, animated)
				r.tick = r.tick.Add(-time.Duration(shift) * 23 * time.Millisecond)
				play(r)
				r.inTime(fmt.Sprint(name, ", animated ", animated, ", shift ", shift))
			}
		}
	}
}

// What an arrow can ask for next is painted while the selection rests.
func TestNeighboursArePaintedAhead(t *testing.T) {
	for _, animated := range []bool{true, false} {
		r := newRemote(t, animated)
		r.press(2)
		r.run(2 * time.Second)
		// The box art of a neighbour can arrive while the selection rests.
		red := &r.view.Rows[Consoles][3]
		red.Art = "late"
		r.view.Tiles = map[string]*Tile{"late": tile(t, "n64", color.RGBA{200, 20, 20, 255}, image.Pt(50, 50))}
		r.DrawArt(r.dst, r.view, "late")
		r.run(4 * time.Second)
		for i := range 5 {
			if item := &r.view.Rows[Consoles][i]; r.stage.Stills.Ready(r.view.lookOf(item)) == nil {
				t.Errorf("animated %v: console %d has no still", animated, i)
			}
		}
		if !animated && !r.Idle() {
			t.Error("the loop goes on without work")
		}
	}
}

var consoleNames = []string{"Game Boy", "Game Boy Color", "Game Boy Advance", "Nintendo 64", "GameCube", "Nintendo DS", "Nintendo 3DS", "Super Nintendo", "NES", "Famicom Disk System", "Wolf apps"}

func consolesNamed(t testing.TB, names ...string) View {
	view := testView(t)
	items := make([]Item, len(names))
	for i, name := range names {
		items[i] = view.Rows[Consoles][i%5]
		items[i].Key, items[i].Title, items[i].Detail, items[i].Note = name, name, "12 games", "A note."
	}
	view.State = &State{Names: names}
	view.Rows[Consoles] = items
	return view.at(Consoles, 0)
}

// The names of the consoles have one size, and what is under them one place.
func TestConsoleNamesHaveOneSize(t *testing.T) {
	const long = "The Very Long Name Of A Console That Nobody Ever Made For A Television"
	for name, names := range map[string][]string{
		"all": consoleNames, "one": {"Game Boy"}, "unknown": append([]string{"Odd Machine"}, consoleNames...),
		"long": append([]string{long, "Super Nintendo Entertainment"}, consoleNames...),
	} {
		view := consolesNamed(t, names...)
		s, dst := newScreen(t)
		s.Draw(dst, view)
		usual, _, _ := s.hero.Title("Game Boy Advance", theme.EventTitleSizes, 1)
		if s.nameSize < usual || name != "one" && s.nameSize != usual {
			t.Errorf("%s: the names have size %d, and Game Boy Advance fits at %d", name, s.nameSize, usual)
		}
		var below *image.RGBA
		under := image.Rect(theme.Left, theme.EventMetaY+theme.EventTitleLead+s.nameSize+theme.EventDetailGap-theme.SummarySize*3/4, theme.Left+theme.EventTextWidth, theme.GameHeroBottom)
		for i := range names {
			next := view.at(Consoles, i)
			size, _, lines := s.title(names[i], &next)
			if fits := s.hero.Bold.Reach(s.nameSize, names[i]) <= theme.EventTextWidth; fits != (size == s.nameSize) || fits && len(lines) != 1 {
				t.Errorf("%s: %q has size %d in %d lines", name, names[i], size, len(lines))
			}
			s.DrawChange(dst, view, next)
			same(t, s, dst, next, names[i])
			view = next
			// The same accent and an empty scene leave only the positions.
			plain := image.NewRGBA(tv)
			next.Rows[Consoles][i].Look = look("gb")
			s.drawHero(plain, &next)
			if below == nil {
				below = plain
			} else if changed(below, plain, under) {
				t.Errorf("%s: the text under %q stands in another place", name, names[i])
			}
		}
	}
}

func TestSettingTurnsMotionOff(t *testing.T) {
	s, dst := newScreen(t)
	view := testView(t)
	s.Draw(dst, view)
	for on, now := false, start; now.Before(start.Add(2 * time.Second)); now = now.Add(theme.EventFrame) {
		if view.Animated != on {
			view.Animated = on
			s.Draw(dst, view)
		}
		if regions, page := s.Advance(dst, now); page || len(regions) > 0 {
			t.Fatal("something moves")
		}
	}
	view.Animated = true
	s.Draw(dst, view)
	moved := 0
	for i := range 20 {
		regions, _ := s.Advance(dst, view.Now.Add(time.Duration(i)*theme.EventFrame))
		moved += len(regions)
	}
	if moved == 0 {
		t.Error("nothing moves after the setting was turned on")
	}
}

func TestIdleFramesNeedNoMemory(t *testing.T) {
	matches := listView(t, Matches, 60, false)
	for name, view := range map[string]View{"start page": testView(t), "list": listView(t, Games, 60, false), "match": matches, "keyboard": matches.typing("har", 3, "", "")} {
		for _, animated := range []bool{true, false} {
			s, dst := newScreen(t)
			view.Animated = animated
			s.Draw(dst, view)
			now := start
			if n := testing.AllocsPerRun(200, func() { now = now.Add(theme.EventFrame); s.Advance(dst, now) }); n > 0 {
				t.Errorf("%s, animated %v: %v allocations", name, animated, n)
			}
		}
	}
}

func TestPlace(t *testing.T) {
	list := func(keys string) (items []Item) {
		for _, key := range strings.Fields(keys) {
			items = append(items, Item{Key: key})
		}
		return items
	}
	page := func(recent, consoles string) *State {
		return &State{Rows: [rows][]Item{list(recent), list(consoles)}}
	}
	expect := func(st *State, p Place, key string, index int) {
		t.Helper()
		if got := st.Selected(p).Key; got != key || st.Index(p) != index {
			t.Errorf("at %s, entry %d, want %s, entry %d", got, st.Index(p), key, index)
		}
	}
	st := page("a b c", "x y z")
	p := st.Follow(Place{})
	expect(st, p, "a", 1)
	p = st.Select(p, 3)
	expect(st, p, "c", 3)
	if _, ok := st.Switch(p, false); ok {
		t.Error("a row above the first one")
	}
	p, _ = st.Switch(p, true)
	p = st.Select(p, 5)
	expect(st, p, "y", 5)
	// The game moved to the front, and the console kept its place.
	st = page("c a b", "x y z")
	p = st.Follow(p)
	expect(st, p, "y", 5)
	p, _ = st.Switch(p, false)
	expect(st, p, "c", 1)
	// The game was removed, so the next one takes over.
	p = st.Select(p, 2)
	st = page("c b", "x y z")
	p = st.Follow(p)
	expect(st, p, "b", 2)
	// A page without answer has its own row and keeps the place.
	offline := &State{}
	offline.Rows[Choices] = list("refresh wolf")
	p = offline.Follow(p)
	expect(offline, p, "refresh", 1)
	p = offline.Select(p, 2)
	expect(offline, p, "wolf", 2)
	if _, _, ok := offline.Other(p); ok {
		t.Error("a second row without an answer")
	}
	p = st.Follow(p)
	expect(st, p, "b", 2)
	// Recent games that fail to load for a moment do not lose the row.
	partial := page("", "x y z")
	partial.Partial = true
	p = partial.Follow(p)
	expect(partial, p, "y", 2)
	expect(st, st.Follow(p), "b", 2)
	// After the last one is gone, the consoles stay, also when a game returns.
	st = page("", "x y z")
	p = st.Follow(p)
	expect(st, p, "y", 2)
	st = page("n", "x y z")
	p = st.Follow(p)
	expect(st, p, "y", 3)
	p.Search = true
	if st.Index(p) != 0 || !st.Follow(p).Search {
		t.Error("Search lost the keys")
	}
}

func TestLongTextsStayInTheirArea(t *testing.T) {
	view := testView(t)
	view.Notice = longName
	for i := range view.Rows[Recent] {
		view.Rows[Recent][i].Title, view.Rows[Recent][i].Detail = longName, longName
		if i == 1 {
			view.Rows[Recent][i].Title = strings.Repeat("Longword", 12)
		}
	}
	view.Rows[Consoles][0].Title = longName
	view.Rows[Consoles][0].Note = longName
	view.Rows[Recent][2].Title = ""
	choices := testView(t)
	choices.State = &State{}
	choices.Rows[Choices] = []Item{{Title: "Refresh", Headline: longName, Action: "Refresh", Look: look("")}}
	choices.Notice = "Loading"
	for name, v := range map[string]View{"game": view, "word": view.at(Recent, 1), "no name": view.at(Recent, 2), "console": view.at(Consoles, 0), "no answer": choices} {
		s, dst := newScreen(t)
		s.Draw(dst, v)
		bare := clone(dst)
		// Everything that the hero draws must fit in the area it cleans up.
		s.stage.Paint(dst, tv)
		s.stage.Paint(bare, tv)
		s.drawHero(dst, &v)
		if n := strays(bare, dst, []image.Rectangle{heroArea(&v)}); n > 0 {
			t.Errorf("%s: %d pixels outside the area", name, n)
		}
	}
}

func TestNewTile(t *testing.T) {
	if _, err := NewTile("gb", strings.NewReader("no picture")); err == nil {
		t.Error("a broken cover gives a tile")
	}
	if grey := tile(t, "gb", color.Gray{Y: 90}, image.Pt(50, 50)); grey.tinted {
		t.Error("grey art changes the colours")
	}
	red := tile(t, "gba", color.RGBA{R: 220, G: 30, B: 30, A: 255}, image.Pt(300, 150))
	if !red.tinted || red.palette == look("gba").Palette {
		t.Error("red art keeps the colours of the console")
	}
	if at := red.Cover.RGBAAt(theme.GameCoverSize/2, 2); at.A != 0 || red.Cover.Rect.Dx() != theme.GameCoverSize {
		t.Error("the cover of the stream lost its clear border", at)
	}
	if red.art.RGBAAt(theme.GameTileSize/2, 2) != theme.GameTileBack || !red.art.Opaque() {
		t.Error("a wide box needs a quiet border on its tile")
	}
}

func contrast(a, b color.RGBA) float64 {
	light := func(c color.RGBA) float64 {
		linear := func(v uint8) float64 {
			if c := float64(v) / 255; c > .04045 {
				return math.Pow((c+.055)/1.055, 2.4)
			} else {
				return c / 12.92
			}
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B) + .05
	}
	x, y := light(a), light(b)
	return max(x, y) / min(x, y)
}

// gamescene checks the text that lies on a scene. This is the rest.
func TestLabelsStayReadable(t *testing.T) {
	lowest := map[string]float64{}
	check := func(name string, ink, paper color.RGBA, want float64) {
		got := contrast(ink, paper)
		if low, ok := lowest[name]; !ok || got < low {
			lowest[name] = got
		}
		if got < want {
			t.Errorf("%s has contrast %.2f", name, got)
		}
	}
	check("save", theme.EventNote, theme.GameTileBack, 4.5)
	check("pill and hint key", theme.Text, theme.EventInk, 4.5)
	check("hint", theme.Secondary, theme.EventInk, 4.5)
	check("card", theme.EventMuted, theme.EventCard, 4.5)
	for place := range gamescene.Places {
		own := color.RGBA(place.Scene().Inks[theme.GameAccent])
		name := blend(theme.EventCard, own, theme.GameTileTint)
		check("name on a tile", theme.Text, name, 4.5)
		check("name on a dark tile", theme.Secondary, name, 4.5)
		check("icon on a dark tile", blend(name, own, theme.GameTileIconRest), name, 3)
		check("icon on a card", own, theme.EventCard, 3)
		palettes := []theme.GamePalette{place.Scene().Inks}
		for i := range 24 {
			main := float64(i) / 24 * 2 * math.Pi
			palettes = append(palettes, artcolors.Recolor(place.Scene(), artcolors.Hues{Main: main, Second: main + 1}))
		}
		for _, palette := range palettes {
			accent := color.RGBA(palette[theme.GameAccent])
			card := blend(theme.EventCard, accent, theme.GameCardTint)
			check("event save", accent, theme.GameTileBack, 4.5)
			check("button", theme.EventInk, accent, 4.5)
			check("button without focus", accent, theme.EventCard, 4.5)
			check("arrow", accent, theme.EventInk, 4.5)
			check("focused card", theme.EventMuted, card, 4.5)
			check("card under the header", theme.EventMuted, blend(theme.EventCard, accent, theme.GameCardRest), 4.5)
			check("icon on a focused card", own, card, 3)
		}
	}
	for name, low := range lowest {
		t.Logf("%s: %.1f", name, low)
	}
}

func TestHints(t *testing.T) {
	view := testView(t)
	one := view
	one.State = &State{Rows: [rows][]Item{view.Rows[Recent][:1], view.Rows[Consoles][:1]}}
	header := view
	header.Place.Search = true
	settings := header
	settings.Header = AtSettings
	for want, v := range map[string]View{
		"Left and Right Browse, Down Consoles, Up Search, OK Open, Back Return": view,
		"Left and Right Browse, Up Recently played, OK Open, Back Return":       view.at(Consoles, 1),
		"Down Consoles, Up Search, OK Open, Back Return":                        one,
		"OK Search, Right Settings, Down or Back Recently played":               header,
		"OK Settings, Left Search, Right Home, Down or Back Recently played":    settings,
	} {
		var got []string
		for _, hint := range keys(&v) {
			got = append(got, hint.Key+" "+hint.Action)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%v, want %s", got, want)
		}
	}
}

func benchmarkChange(b *testing.B, from, to View) {
	s, dst := newScreen(b)
	s.Draw(dst, from)
	s.Draw(dst, to)
	b.ReportAllocs()
	for b.Loop() {
		s.DrawChange(dst, from, to)
		from, to = to, from
	}
}

func BenchmarkSelection(b *testing.B) {
	view := testView(b)
	benchmarkChange(b, view.at(Recent, 0), view.at(Recent, 1))
}

func BenchmarkSelectionMovesShelf(b *testing.B) {
	view := testView(b)
	benchmarkChange(b, view.at(Recent, 4), view.at(Recent, 5))
}

func BenchmarkConsole(b *testing.B) {
	view := testView(b)
	benchmarkChange(b, view.at(Consoles, 0), view.at(Consoles, 1))
}

func BenchmarkRow(b *testing.B) {
	view := testView(b)
	benchmarkChange(b, view.at(Recent, 0), view.at(Consoles, 0))
}

func BenchmarkFullPage(b *testing.B) {
	s, dst := newScreen(b)
	view := testView(b)
	b.ReportAllocs()
	for b.Loop() {
		s.Draw(dst, view)
	}
}

func BenchmarkFrame(b *testing.B) {
	s, dst := newScreen(b)
	s.Draw(dst, testView(b))
	now := start
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(theme.EventFrame)
		s.Advance(dst, now)
	}
}

func BenchmarkTile(b *testing.B) {
	data := box(color.RGBA{R: 200, G: 90, B: 40, A: 255}, image.Pt(512, 512))
	for b.Loop() {
		if _, err := NewTile("gba", bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}
