package app

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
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
	size   int // of a page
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
	hold, err := f.hold[query+"/"+cursor], f.err
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() != nil {
		f.ended++
	}
	if err != nil {
		return games.Page{}, err
	}
	var all []games.Game
	for i, name := range f.names {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(query)) {
			all = append(all, games.Game{ID: "g" + strconv.Itoa(i), SystemID: system, Title: name, HasCover: true})
		}
	}
	first, _ := strconv.Atoi(cursor)
	end := min(first+f.size, len(all))
	page := games.Page{Games: all[first:end]}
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

func TestListLoadsMore(t *testing.T) {
	f := testList(25, 10)
	r := startConsole(t, f, shelfOptions{})
	r.tap(input.Down, input.Right, input.Right, input.Right)
	hold := make(chan struct{})
	f.mu.Lock()
	f.hold["/10"] = hold
	f.mu.Unlock()
	r.actions <- input.Action{Kind: input.OK}
	f.requested(t, "/10")
	waitFor(t, "the notice", func() bool { return r.says("Loading") })
	r.tap(input.OK) // nothing opens meanwhile
	close(hold)
	waitFor(t, "the games", func() bool { return !r.says("Loading") })
	r.selects("g10")
	// A failure keeps the games, and the next OK tries again.
	r.tap(input.Down, input.Right, input.Right, input.Right)
	f.mu.Lock()
	f.err = errors.New("The games service is busy.")
	f.mu.Unlock()
	r.actions <- input.Action{Kind: input.OK}
	waitFor(t, "the error", func() bool { return r.says("The games service is busy.") })
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	// The player walks on while the rest loads, and stays there.
	hold = make(chan struct{})
	f.mu.Lock()
	f.hold["/20"] = hold
	f.mu.Unlock()
	r.tap()
	r.actions <- input.Action{Kind: input.OK}
	waitFor(t, "the request", func() bool { return len(f.requests()) == 4 })
	r.tap(input.Left, input.Up)
	close(hold)
	r.frame()
	r.selects("g12")
	if got := strings.Join(f.requests(), " "); got != "/ /10 /20 /20" {
		t.Error("requests:", got)
	}
	r.finish()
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

// A game opens while More is loading, and More works again after it.
func TestGameDuringMoreKeepsMoreWorking(t *testing.T) {
	f := testList(3, 2)
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	hold := make(chan struct{})
	defer close(hold)
	f.mu.Lock()
	f.hold["harbor/2"] = hold
	f.mu.Unlock()
	r.tap(input.Right, input.Right, input.OK)
	f.requested(t, "harbor/2")
	r.tap(input.OK, input.Left)
	r.selects("g1")
	r.tap(input.Right, input.OK)
	waitFor(t, "More again", func() bool { return len(f.requests()) == 3 })
	r.turn(input.Back)
	r.finish()
}

func TestSearchLoadsMore(t *testing.T) {
	f := testList(5, 2)
	r := startSearch(t, f)
	r.write("harbor")
	f.requested(t, "harbor/")
	r.tap()
	r.actions <- input.Action{Kind: input.Right}
	r.frame()
	r.tap(input.Right, input.Right)
	r.turn(input.OK)
	r.selects("g2")
	r.turn(input.Up)
	r.turn(input.Down) // from Search on the last line of keys
	r.selects("g2")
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
	all := addGamePage(first, next, gamehome.Games)
	if len(all.entries) != 5 || len(all.gameHome.Rows[gamehome.Games]) != 4 || all.entries[3].row.Title != "Harbor 2" || len(first.entries) != 4 || first.entries[3].row.Title != "More" {
		t.Error("wrong entries", len(all.entries), len(first.entries))
	}
}
