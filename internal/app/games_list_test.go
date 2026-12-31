package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
)

// listFixture serves many games in pages. A search finds the games whose name
// begins with the query.
type listFixture struct {
	shelfFixture
	*listState
}

type listState struct {
	mu     sync.Mutex
	names  []string
	size   int  // of a page
	then   int  // of the later ones, when they differ
	empty  int  // pages without games come first
	tail   bool // and one comes last
	err    error
	hold   map[string]chan struct{} // by query, answers in spite of a cancel
	asked  []string                 // "query/cursor", in order
	ended  int                      // requests that were cancelled
	art    map[string]int           // covers asked for, by game
	noArt  bool                     // covers wait until their request ends
	unborn int                      // and so many did
}

func testList(count, size int) listFixture {
	f := listFixture{testShelf(0), &listState{size: size, hold: map[string]chan struct{}{}, art: map[string]int{}}}
	for i := range count {
		f.names = append(f.names, fmt.Sprint("Harbor ", i))
	}
	return f
}

func (f listFixture) Games(ctx context.Context, system, query, cursor string) (games.Page, error) {
	f.mu.Lock()
	f.asked = append(f.asked, query+"/"+cursor)
	hold := f.hold[query+"/"+cursor]
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() != nil {
		f.ended++
	}
	if f.err != nil {
		return games.Page{}, f.err
	}
	if n, _ := strconv.Atoi(strings.TrimPrefix(cursor, "empty")); f.empty > 0 && (cursor == "" || strings.HasPrefix(cursor, "empty")) {
		if n+1 < f.empty {
			return games.Page{NextCursor: "empty" + strconv.Itoa(n+1)}, nil
		}
		return games.Page{NextCursor: "0"}, nil
	}
	var all []games.Game
	for i, name := range f.names {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(query)) {
			all = append(all, games.Game{ID: "g" + strconv.Itoa(i), SystemID: system, Title: name, HasCover: true})
		}
	}
	first, _ := strconv.Atoi(cursor)
	size := f.size
	if first > 0 && f.then > 0 {
		size = f.then
	}
	end := min(first+size, len(all))
	page := games.Page{Games: all[first:end]}
	if cursor == "tail" {
		return games.Page{}, nil
	}
	if f.tail && end == len(all) {
		page.NextCursor = "tail"
	}
	if end < len(all) {
		page.NextCursor = strconv.Itoa(end)
	}
	return page, nil
}

func (f listFixture) Cover(ctx context.Context, id string) (io.ReadCloser, error) {
	f.mu.Lock()
	f.art[id]++
	wait := f.noArt
	f.mu.Unlock()
	if wait {
		<-ctx.Done()
		f.mu.Lock()
		f.unborn++
		f.mu.Unlock()
		return nil, ctx.Err()
	}
	return f.shelfFixture.Cover(ctx, id)
}

// Checkpoints gives each game a page of its own.
func (f listFixture) Checkpoints(_ context.Context, id string, _ games.Save) ([]games.Checkpoint, error) {
	f.calls <- "open " + id
	return []games.Checkpoint{{ID: "c", Kind: "auto", Created: testNow, Compatible: true}}, nil
}

func (f listFixture) library(t *testing.T) gameLibrary {
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	return gameLibrary{gamesScreen: g, labels: map[string]string{"gba": "Game Boy Advance"}, counts: map[string]int{"gba": len(f.names)}, names: []string{"Game Boy Advance"}}
}

func startConsole(t *testing.T, f listFixture, options shelfOptions) eventRun {
	t.Helper()
	f.covers = func(string) ([]byte, error) { return plainCover(color.RGBA{R: 200, A: 255}), nil }
	options.root = f.library(t).list("gba", "", "")
	return startShelf(t, f.shelfFixture, options)
}

func startSearch(t *testing.T, f listFixture) eventRun {
	t.Helper()
	f.covers = func(string) ([]byte, error) { return plainCover(color.RGBA{R: 200, A: 255}), nil }
	options := shelfOptions{root: f.library(t).search("gba").open}
	return startShelf(t, f.shelfFixture, options)
}

func (f listFixture) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.asked...)
}

func (f listFixture) requested(t *testing.T, call string) {
	t.Helper()
	waitFor(t, "the request "+call, func() bool {
		list := f.requests()
		return len(list) > 0 && list[len(list)-1] == call
	})
}

func (r eventRun) write(text string) {
	r.actions <- input.Action{Kind: input.Text, Text: text}
}

// turn presses a key that leads to a page which needs no load.
func (r eventRun) turn(key input.Kind) {
	r.t.Helper()
	r.tap()
	r.actions <- input.Action{Kind: key}
	r.frame()
}

// selects says that OK opens a game, and returns to the list.
func (r eventRun) selects(id string) {
	r.t.Helper()
	r.tap()
	r.page(input.OK)
	r.expect("open " + id)
	r.back(1)
	r.tap()
}

func TestListReturnsToItsGame(t *testing.T) {
	r := startConsole(t, testList(30, 100), shelfOptions{})
	r.selects("g0")
	r.tap(input.Down, input.Right, input.Right, input.Right)
	r.selects("g10")
	r.selects("g10")
	r.tap(input.Down, input.Down, input.Down) // the last line is short
	r.selects("g29")
	r.tap(input.Left, input.Up, input.Up, input.Up, input.Up, input.Down)
	r.selects("g7")
	r.finish()
}

func (f listFixture) set(change func(*listState)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f.listState)
}

// The list loads its next part by itself, one at a time, and only when the
// selection is close to the end.
func TestListLoadsMore(t *testing.T) {
	f := testList(150, 42) // six lines
	hold := make(chan struct{})
	f.set(func(s *listState) { s.hold["/42"] = hold })
	r := startConsole(t, f, shelfOptions{})
	r.tap(input.Right, input.Down)
	r.quiet()
	if got := f.requests(); len(got) != 1 {
		t.Fatal("too early:", got)
	}
	r.tap(input.Down) // three lines are left
	f.requested(t, "/42")
	r.tap(input.Down)
	r.selects("g22") // OK works meanwhile, and the request goes on
	close(hold)
	r.quiet()        // it arrives
	r.selects("g22") // the focus stayed
	// Until the selection enters the new part, nothing else is asked for.
	r.tap(input.Down, input.Down)
	r.quiet()
	if got := strings.Join(f.requests(), " "); got != "/ /42" {
		t.Error("requests:", got)
	}
	r.selects("g36")
	r.finish()
}

// A held Down waits on the tile and goes on in the next part.
func TestHeldDownThroughTheParts(t *testing.T) {
	f := testList(70, 28)
	hold, last := make(chan struct{}), make(chan struct{})
	f.set(func(s *listState) { s.hold["/28"], s.hold["/56"] = hold, last })
	r := startConsole(t, f, shelfOptions{})
	f.requested(t, "/28")
	for range 8 {
		r.actions <- input.Action{Kind: input.Down, Repeat: true}
	}
	r.tap(input.OK) // the tile only says that it loads
	r.quiet()
	close(hold)
	f.requested(t, "/56") // the selection is in the new part, which is short
	r.rest()
	shown := r.screen.Shown()
	close(last)
	waitFor(t, "the last part", func() bool { return r.screen.Shown() != shown })
	r.rest()
	for range 8 {
		r.actions <- input.Action{Kind: input.Down, Repeat: true}
		time.Sleep(5 * time.Millisecond)
	}
	r.selects("g63")
	if got := strings.Join(f.requests(), " "); got != "/ /28 /56" {
		t.Error("requests:", got)
	}
	r.finish()
}

func TestListRetriesAfterAnError(t *testing.T) {
	f := testList(25, 10)
	hold := make(chan struct{})
	f.set(func(s *listState) { s.hold["/10"] = hold })
	r := startConsole(t, f, shelfOptions{})
	f.requested(t, "/10")
	f.set(func(s *listState) { s.err = errors.New("The games service is busy.") })
	close(hold)
	waitFor(t, "the error", func() bool { return r.says("The games service is busy.") })
	r.selects("g0") // the games stay
	r.quiet()       // and nothing asks again by itself
	f.set(func(s *listState) { s.err = nil })
	r.tap(input.Down, input.Right, input.Right, input.Right)
	r.actions <- input.Action{Kind: input.OK, Repeat: true}
	r.quiet()
	if n := len(f.requests()); n != 2 {
		t.Fatal(n, "requests")
	}
	r.tap(input.OK)
	waitFor(t, "the next part", func() bool { return len(f.requests()) == 4 }) // its first game has the focus
	r.selects("g10")
	r.finish()
}

// Parts can be empty although others follow.
func TestEmptyPartsEndSomewhere(t *testing.T) {
	for name, test := range map[string]struct {
		empty int
		games int
		want  int // requests
	}{"then games": {3, 1, 4}, "then nothing": {3, 0, 4}, "no end": {1000, 0, 1 + theme.GameEmptyPages}} {
		t.Run(name, func(t *testing.T) {
			f := testList(test.games, 10)
			f.set(func(s *listState) { s.empty = test.empty })
			r := startConsole(t, f, shelfOptions{})
			if n := len(f.requests()); n != test.want {
				t.Error(n, "requests")
			}
			r.tap(input.Down, input.Right, input.Left)
			r.quiet()
			if n := len(f.requests()); n != test.want {
				t.Error("goes on asking:", n)
			}
			switch {
			case test.games > 0:
				r.selects("g0")
			case test.empty == 1000:
				r.tap(input.OK) // asks for the next ones, once
				waitFor(t, "the next requests", func() bool { return len(f.requests()) == 2*test.want })
				f.set(func(s *listState) { s.empty = 0 })
				r.quiet()
				r.tap(input.OK) // and now the rest is empty
				waitFor(t, "the last request", func() bool { return len(f.requests()) == 2*test.want+1 })
				r.tap(input.OK, input.Down, input.Left)
			}
			r.finish()
		})
	}
}

func TestListWithoutGames(t *testing.T) {
	f := testList(0, 10)
	f.err = errors.New("The games service is busy.")
	r := startConsole(t, f, shelfOptions{})
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	r.page(input.OK) // Refresh, and then there are no games
	f.names = []string{"Harbor"}
	r.tap(input.OK, input.Left, input.Right, input.Down)
	r.quiet()
	if n := len(f.requests()); n != 2 {
		t.Error(n, "requests")
	}
	r.finish()
}

// An OK that was pressed before the list came on screen opens nothing.
func TestListNeedsAFreshOK(t *testing.T) {
	r := startConsole(t, testList(5, 10), shelfOptions{})
	r.actions <- input.Action{Kind: input.OK, At: time.Now().Add(-time.Minute)}
	r.actions <- input.Action{Kind: input.OK, Repeat: true}
	r.quiet()
	r.selects("g0")
	r.finish()
}

// Only the art near the screen is asked for, and what scrolled away is dropped.
func TestListArtStaysNearTheScreen(t *testing.T) {
	const near = (theme.GameGridRows + 2*theme.GameRowsReach) * theme.GameTilesShown
	f := testList(3600, 3600)
	r := startConsole(t, f, shelfOptions{})
	asked := func() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.art) }
	first := (theme.GameGridRows + theme.GameRowsReach) * theme.GameTilesShown
	waitFor(t, "the art", func() bool { return asked() == first })
	time.Sleep(50 * time.Millisecond)
	if n := asked(); n != first || first > near || near > theme.GameTiles {
		t.Fatalf("%d covers for the first screen, and room for %d", n, theme.GameTiles)
	}
	f.mu.Lock()
	f.noArt = true
	f.mu.Unlock()
	for range 200 {
		r.tap(input.Down)
	}
	f.mu.Lock()
	stopped, all := f.unborn, len(f.art)-first
	f.mu.Unlock()
	if all < 20 || stopped < all-1 {
		t.Errorf("%d of %d covers that scrolled away were dropped", stopped, all)
	}
	r.finish()
}

// A load says so only when it takes long.
func TestQuickReturnShowsNoLoading(t *testing.T) {
	f := bothSaves()
	r := startShelf(t, f, shelfOptions{})
	r.page(input.OK)
	r.expect("open r0")
	r.actions <- input.Action{Kind: input.Back}
	for began := time.Now(); time.Since(began) < theme.GameLoadingAfter/2; time.Sleep(5 * time.Millisecond) {
		if r.says("Loading") {
			t.Fatal("Loading shows at once")
		}
	}
	waitFor(t, "the notice of a slow load", func() bool { return r.says("Loading") })
	close(f.labels)
	waitFor(t, "the tiles", func() bool { return !r.says("Loading") })
	r.finish()
}

func TestSearchFindsAsYouType(t *testing.T) {
	f := testList(30, 10)
	f.names[7] = "Tide"
	r := startSearch(t, f)
	r.write("ti")
	f.requested(t, "ti/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right} // the end of the keyboard
	r.frame()
	r.selects("g7")
	r.turn(input.Back) // the keyboard, with the query
	r.write("x")
	f.requested(t, "tix/")
	waitFor(t, "no matches", func() bool { return r.saysAtKeyboard("Try fewer letters.") })
	r.tap(input.Right, input.Down, input.OK) // OK presses Search
	r.quiet()
	r.finish()
}

// saysAtKeyboard looks for the hint under the keyboard.
func (r eventRun) saysAtKeyboard(hint string) bool {
	return r.writtenAt(theme.GameStatusY+theme.GameStatusLine, theme.GameStatusY+theme.GameStatusLine+1, theme.Left, theme.EventMuted, hint)
}

// The answer to an older query is late, and no key opens a match of it.
func TestSearchIgnoresOldAnswers(t *testing.T) {
	f := testList(3, 10)
	f.names[1], f.names[2] = "Tide", "Tower"
	hold := make(chan struct{})
	f.hold["t/"] = hold
	r := startSearch(t, f)
	r.write("t")
	f.requested(t, "t/")
	r.write("o")
	r.tap(input.Right) // goes to the matches when they come
	close(hold)
	f.requested(t, "to/")
	r.frame()
	r.selects("g2")
	f.mu.Lock()
	if f.ended != 1 {
		t.Error("the old request was not cancelled")
	}
	f.mu.Unlock()
	// New letters drop the matches at once.
	hold = make(chan struct{})
	f.mu.Lock()
	f.hold["tox/"] = hold
	f.mu.Unlock()
	r.turn(input.Back)
	r.write("x")
	r.tap(input.Right, input.OK, input.OK)
	r.quiet()
	close(hold)
	r.finish()
}

// Deleting the last letter sends no request, but it ends the one that runs.
func TestSearchDropsTheAnswerAfterDelete(t *testing.T) {
	f := testList(3, 10)
	hold := make(chan struct{})
	f.hold["h/"] = hold
	r := startSearch(t, f)
	r.write("h")
	f.requested(t, "h/")
	r.tap(input.Left, input.OK) // Delete
	close(hold)
	time.Sleep(50 * time.Millisecond)
	f.mu.Lock()
	if f.ended != 1 {
		t.Error("the request was not cancelled")
	}
	f.mu.Unlock()
	if !r.saysAtKeyboard("Titles from Game Boy Advance.") {
		t.Error("the late answer is on the page")
	}
	r.finish()
}

// The service is small. Fast typing sends one request.
func TestSearchWaitsForTheTyping(t *testing.T) {
	f := testList(3, 10)
	r := startSearch(t, f)
	for _, letter := range "harbor" {
		r.write(string(letter))
	}
	f.requested(t, "harbor/")
	if n := len(f.requests()); n != 1 {
		t.Error(n, "requests")
	}
	r.tap()
	r.finish()
}

func TestSearchFailureAndRetry(t *testing.T) {
	f := testList(3, 10)
	f.err = errors.New("no answer")
	r := startSearch(t, f)
	r.write("harbor")
	waitFor(t, "the hint", func() bool { return r.saysAtKeyboard("Check the connection, then choose Search to retry.") })
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	r.actions <- input.Action{Kind: input.OK} // typing leaves the focus on Search
	r.frame()
	r.selects("g0")
	r.turn(input.Back)
	r.finish()
}

// A game opens while more matches load, and the answer waits for the return.
func TestGameDuringMoreKeepsTheRequest(t *testing.T) {
	f := testList(3, 2)
	hold := make(chan struct{})
	f.set(func(s *listState) { s.hold["harbor/2"] = hold })
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	f.requested(t, "harbor/2")
	r.tap(input.Right)
	r.page(input.OK)
	r.expect("open g1")
	close(hold) // the answer comes while the game covers the matches
	time.Sleep(50 * time.Millisecond)
	r.press(input.Action{Kind: input.Back})
	r.tap(input.Right)
	r.selects("g2")
	if got := strings.Join(f.requests(), " "); got != "harbor/ harbor/2" {
		t.Error("requests:", got)
	}
	r.turn(input.Back)
	r.finish()
}

func TestSearchLoadsMore(t *testing.T) {
	f := testList(100, 40)
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	r.tap(slices.Repeat([]input.Kind{input.Right}, 17)...)
	r.quiet()
	if got := f.requests(); len(got) != 1 {
		t.Fatal("too early:", got)
	}
	r.tap(input.Right)
	f.requested(t, "harbor/40")
	r.tap(slices.Repeat([]input.Kind{input.Right}, 4)...)
	r.selects("g22")
	r.turn(input.Up)
	r.turn(input.Down) // from Search on the last line of keys
	r.selects("g22")
	if got := f.requests(); len(got) != 2 {
		t.Error("requests:", got)
	}
	r.turn(input.Back)
	r.finish()
}

func TestGamePagesAreAdded(t *testing.T) {
	f := testList(4, 2)
	g := f.library(t)
	first, err := g.list("gba", "", "")(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	next, _ := g.list("gba", "", "2")(t.Context())
	all := first
	all.showMore(false)
	loading := all
	all.addMore(next)
	if len(all.entries) != 5 || len(all.gameHome.Rows[gamehome.Games]) != 4 || all.entries[3].row.Title != "Harbor 2" ||
		len(loading.entries) != 4 || loading.entries[3].row.Title != "Loading more games" || len(first.entries) != 3 {
		t.Error("wrong entries", len(all.entries), len(loading.entries), len(first.entries))
	}
}

// Down and OK were pressed while the tile that loads stood in this place.
func TestOldOKOpensNoNewMatch(t *testing.T) {
	f := testList(4, 2)
	hold := make(chan struct{})
	f.set(func(s *listState) { s.hold["harbor/2"] = hold })
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	f.requested(t, "harbor/2")
	r.tap(input.Right, input.Right) // the tile
	r.turn(input.Up)
	pressed := time.Now()
	close(hold)
	r.frame()
	r.sendAt(pressed, input.Down, input.OK)
	r.quiet()
	r.selects("g2")
	r.turn(input.Back)
	r.finish()
}

// A letter that the player goes on to choose keeps the keys.
func TestTypingOnCancelsTheJump(t *testing.T) {
	f := testList(4, 10)
	hold := make(chan struct{})
	f.set(func(s *listState) { s.hold["harbor/"] = hold })
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap(input.Down, input.Left) // wait for the matches, and then rather go to Delete
	close(hold)
	r.quiet()
	r.actions <- input.Action{Kind: input.OK}
	f.requested(t, "harbo/")
	r.quiet() // no game opens
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)
}

// The keyboard is there at once, and so it takes each letter.
func TestSearchTakesLettersAtOnce(t *testing.T) {
	for range 5 {
		f := testList(3, 10)
		r := startConsole(t, f, shelfOptions{})
		r.tap(input.Up)
		r.actions <- input.Action{Kind: input.OK}
		for _, letter := range "harbor" {
			r.write(string(letter))
		}
		waitFor(t, "a request", func() bool { return len(f.requests()) == 2 })
		f.requested(t, "harbor/")
	}
}

func TestSearchRetryHidesTheOldAdvice(t *testing.T) {
	f := testList(3, 10)
	route := &catalogRoute{page: catalogPage{gameScope: allConsoles, search: f.library(t).search("").opening.search}, search: &catalogSearch{}}
	route.clearGames()
	route.query, route.search.key = "harbor", searchkeys.Count-1
	route.foundGames(catalogPage{}, errors.New("no answer"))
	if !strings.Contains(route.search.notice, "retry") {
		t.Fatal("no advice:", route.search.notice)
	}
	navigation := catalogNavigation{source: make(chan input.Action)}
	if _, step := navigation.moveSearch(route, input.Action{Kind: input.OK}, headerNone, true, false); step.load == nil || strings.Contains(route.search.notice, "retry") {
		t.Errorf("asks %v and still says %q", step.load != nil, route.search.notice)
	}
}

// Large covers must not be in memory side by side, and one that scrolled away
// is not worth the work.
func TestOneCoverIsDecodedAtATime(t *testing.T) {
	f := testList(60, 100)
	f.covers = func(string) ([]byte, error) { return plainCover(color.RGBA{R: 200, A: 255}), nil }
	page, err := f.library(t).list("gba", "", "")(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	route := &catalogRoute{page: page}
	route.place = page.gameHome.Follow(gamehome.Place{})
	tiles := newGameTiles()
	tiles.brush <- struct{}{} // one is at work
	for _, index := range []int{1, 30, 59} {
		route.place = page.gameHome.Select(route.place, index)
		tiles.next(t.Context(), route)
		time.Sleep(30 * time.Millisecond)
	}
	if len(tiles.ready) > 0 {
		t.Fatal("a second cover was decoded")
	}
	<-tiles.brush
	select {
	case result := <-tiles.ready:
		if result.art != "game:g58" || result.tile == nil {
			t.Error("decoded", result.art)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no cover")
	}
	time.Sleep(30 * time.Millisecond)
	if len(tiles.ready) > 0 || len(tiles.brush) > 0 {
		t.Error("the covers that scrolled away were decoded too")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	tiles.alone(ctx, func() { t.Error("works for nobody") })
}

// Short parts do not follow each other while nobody looks at them.
func TestOnlyOnePartWaitsAhead(t *testing.T) {
	f := testList(60, 8)
	r := startConsole(t, f, shelfOptions{})
	f.requested(t, "/8")
	r.quiet()
	r.tap(input.Right)
	r.quiet()
	if got := strings.Join(f.requests(), " "); got != "/ /8" {
		t.Error("requests:", got)
	}
	r.tap(input.Down, input.Down)
	f.requested(t, "/16")
	r.quiet()
	if got := strings.Join(f.requests(), " "); got != "/ /8 /16" {
		t.Error("requests:", got)
	}
	r.finish()
}

// Two games were there all the time, whether the next ones arrive or not.
func TestArrivingGamesLeaveTheOthersAlone(t *testing.T) {
	for name, err := range map[string]error{"arrive": nil, "error": errors.New("The games service is busy.")} {
		t.Run(name, func(t *testing.T) {
			f := testList(25, 10)
			hold := make(chan struct{})
			f.set(func(s *listState) { s.hold["/10"] = hold })
			r := startConsole(t, f, shelfOptions{})
			f.requested(t, "/10")
			r.tap()
			pressed := time.Now()
			f.set(func(s *listState) { s.err = err })
			close(hold)
			r.quiet()
			r.sendAt(pressed, input.Right, input.OK)
			r.expect("open g1")
		})
	}
}

// The answers to two requests overtake an OK that was meant for the tile.
func TestOldOKAfterTwoParts(t *testing.T) {
	f := testList(6, 2)
	first, second := make(chan struct{}), make(chan struct{})
	f.set(func(s *listState) { s.hold["harbor/2"], s.hold["harbor/4"] = first, second })
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	f.requested(t, "harbor/2")
	r.tap(input.Right, input.Right) // the tile
	r.turn(input.Up)
	pressed := time.Now()
	close(first)
	r.frame()
	r.sendAt(pressed, input.Down)
	f.requested(t, "harbor/4")
	close(second)
	r.quiet()
	r.sendAt(pressed, input.OK)
	r.quiet()
	r.selects("g2")
}

// A part can be too short to fill the line.
func TestHeldDownPassesShortParts(t *testing.T) {
	f := testList(40, 10)
	f.set(func(s *listState) { s.then = 3 })
	r := startConsole(t, f, shelfOptions{})
	waitFor(t, "the last game", func() bool {
		r.actions <- input.Action{Kind: input.Down, Repeat: true}
		time.Sleep(5 * time.Millisecond)
		list := f.requests()
		return list[len(list)-1] == "/37"
	})
}

// The match that has the focus stays at its place on screen.
func TestSearchKeepsItsPlace(t *testing.T) {
	f := testList(30, 10)
	hold := make(chan struct{})
	f.set(func(s *listState) { s.hold["harbor/10"], s.noArt = hold, true }) // art would change the colour of the ring
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	f.requested(t, "harbor/10")
	r.tap(slices.Repeat([]input.Kind{input.Right}, 9)...)
	left := theme.Left + 5*theme.GameTilePitch - theme.GameRingGap - theme.GameRing/2
	ring := image.Rect(left, theme.GameTileTop+theme.GameTileSize/2, left+1, theme.GameTileTop+theme.GameTileSize/2+1)
	var before []uint8
	waitFor(t, "a page that rests", func() bool {
		last := r.screen.Snapshot(ring).Pix
		time.Sleep(100 * time.Millisecond)
		before = r.screen.Snapshot(ring).Pix
		return slices.Equal(last, before)
	})
	close(hold)
	r.quiet()
	if after := r.screen.Snapshot(ring).Pix; !slices.Equal(before, after) {
		t.Error("the focus moved")
	}
	r.selects("g9")
}
