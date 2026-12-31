package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// groupFixture is a service that sorts its games by category. The first game of
// a category has the ID of that category with 0 behind it.
type groupFixture struct {
	shelfFixture
	*groupState
}

type groupState struct {
	mu         sync.Mutex
	categories []games.Category
	size       int                      // of a page
	hold       map[string]chan struct{} // by "category/cursor", answers in spite of a cancel
	fails      map[string]error         // by category, and "" for the list of categories
	epoch      int                      // of the library, part of each cursor
	asked      []string                 // "category/cursor", in order
	found      func(query string) []games.Game
	versions   map[string]games.Versions // by the ID of any file
	holdFile   chan struct{}             // until then Versions gives no answer
	failFile   error
	refuse     error    // for a choice
	random     []string // the games that come next
	holdRandom chan struct{}
	files      []string // the IDs that the lookups got
}

func testGroups(counts ...int) groupFixture {
	f := groupFixture{testShelf(0), &groupState{size: 48, hold: map[string]chan struct{}{}, fails: map[string]error{}}}
	for i, category := range []games.Category{{ID: "all", Label: "All games"}, {ID: "platform", Label: "Platform"}, {ID: "puzzle", Label: "Puzzle and board"}, {ID: "japan", Label: "Japan only"}, {ID: "extras", Label: "Extras"}} {
		if i < len(counts) {
			category.Count = counts[i]
			f.categories = append(f.categories, category)
		}
	}
	return f
}

func (f groupFixture) change(change func(*groupState)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f.groupState)
}

func (f groupFixture) Categories(context.Context, string) ([]games.Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.categories), f.fails[""]
}

func groupGame(system string, category games.Category, i int) games.Game {
	return games.Game{ID: fmt.Sprint(category.ID, i), SystemID: system, Title: fmt.Sprintf("%c %s %d", 'A'+i/30, category.Label, i), Versions: 1, Version: "USA"}
}

func (f groupFixture) Grouped(_ context.Context, system, category, query, cursor string) (games.Page, error) {
	call := category + "/" + cursor
	if query != "" {
		call = "?" + query + "/" + cursor
	}
	f.mu.Lock()
	f.asked = append(f.asked, call)
	hold := f.hold[call]
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fails[category]; err != nil {
		return games.Page{}, err
	}
	first := 0
	if epoch, at, ok := strings.Cut(cursor, "-"); ok {
		if epoch != strconv.Itoa(f.epoch) {
			return games.Page{}, games.ErrCursor
		}
		first, _ = strconv.Atoi(at)
	}
	var all []games.Game
	if query != "" {
		all = f.found(query)
	}
	for _, known := range f.categories {
		if query == "" && known.ID == category {
			for i := range known.Count {
				game := groupGame(system, known, i)
				game.Versions = max(1, len(f.versions[game.ID].List))
				all = append(all, game)
			}
		}
	}
	end := min(first+f.size, len(all))
	page := games.Page{Games: all[first:end], Grouped: true}
	if end < len(all) {
		page.NextCursor = fmt.Sprintf("%d-%d", f.epoch, end)
	}
	return page, nil
}

func (f groupFixture) Versions(ctx context.Context, id string) (games.Versions, error) {
	f.mu.Lock()
	hold := f.holdFile
	f.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return games.Versions{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	list, ok := f.versions[id]
	if !ok && f.failFile == nil {
		return list, games.ErrNoRoute
	}
	list.List = slices.Clone(list.List)
	return list, f.failFile
}

func (f groupFixture) file(kind, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files = append(f.files, kind+" "+id)
}

func (f groupFixture) Checkpoints(ctx context.Context, id string, save games.Save) ([]games.Checkpoint, error) {
	if f.versions == nil {
		return f.shelfFixture.Checkpoints(ctx, id, save)
	}
	f.file("checkpoints", id)
	return f.checkpoints, f.wait(ctx)
}
func (f groupFixture) Events(ctx context.Context, id string) (games.EventList, error) {
	f.file("events", id)
	return f.extrasFixture.Events(ctx, id)
}
func (f groupFixture) SaveBackups(ctx context.Context, id string) ([]games.SaveBackup, error) {
	f.file("backups", id)
	return f.backups, f.wait(ctx)
}

// Random gives its games in order, and the last one again and again.
func (f groupFixture) Random(ctx context.Context, system, category string) (games.Game, error) {
	f.mu.Lock()
	f.asked = append(f.asked, "random "+system+" "+category)
	hold := f.holdRandom
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.random) == 0 {
		return games.Game{}, games.ErrGameMissing
	}
	id := f.random[0]
	if len(f.random) > 1 {
		f.random = f.random[1:]
	}
	return games.Game{ID: id, SystemID: system, Title: "Lucky " + id, Versions: 1, Version: "USA"}, nil
}

// ChooseVersion makes the file the one to start, like the service.
func (f groupFixture) ChooseVersion(_ context.Context, id string) error {
	f.calls <- "choose " + id
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil {
		return f.refuse
	}
	for key, list := range f.versions {
		list.Start, list.List = id, slices.Clone(list.List)
		for i := range list.List {
			list.List[i].Chosen = list.List[i].ID == id
		}
		f.versions[key] = list
	}
	return nil
}
func (f groupFixture) ForgetVersion(context.Context, string) error { return games.ErrNoRoute }

func (f groupFixture) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func (f groupFixture) requested(t *testing.T, call string) {
	t.Helper()
	waitFor(t, "the request "+call, func() bool { return slices.Contains(f.requests(), call) })
}

func startGroups(t *testing.T, f groupFixture) eventRun {
	t.Helper()
	g := testGames(t, f.extrasFixture)
	g.catalog, g.memory = f, &gameMemory{}
	library := gameLibrary{gamesScreen: g, labels: map[string]string{"gba": "Game Boy Advance"}, counts: map[string]int{"gba": 900}, names: []string{"Game Boy Advance"}}
	return startShelf(t, f.shelfFixture, shelfOptions{root: library.browse("gba")})
}

// enters goes from the names to the games, names the one that opens, and comes
// back to the names.
func (r eventRun) enters(id string) {
	r.t.Helper()
	r.rest()
	r.tap(input.Down)
	r.selects(id)
	r.turn(input.Back)
	r.rest()
}

func TestCategoryTurnsAtOnce(t *testing.T) {
	f := testGroups(60, 20, 9)
	r := startGroups(t, f)
	r.enters("all0")
	r.tap(input.Right)
	f.requested(t, "platform/")
	r.enters("platform0")
	r.tap(input.Right)
	f.requested(t, "puzzle/")
	r.enters("puzzle0")
	// They stay, so going back asks for nothing.
	r.tap(input.Left)
	r.enters("platform0")
	r.tap(input.Left, input.Left, input.Left)
	r.enters("all0")
	if got := f.requests(); !slices.Equal(got, []string{"all/", "platform/", "puzzle/"}) {
		t.Errorf("requests: %q", got)
	}
	r.finish()
}

// The names turn at once, but the games come later. Until then OK opens nothing.
func TestLateCategoryOpensNoOtherGame(t *testing.T) {
	f := testGroups(60, 20, 9)
	platform, puzzle := make(chan struct{}), make(chan struct{})
	f.hold["platform/"], f.hold["puzzle/"] = platform, puzzle
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Right)
	f.requested(t, "platform/")
	r.tap(input.Down, input.OK, input.OK)
	r.quiet()
	r.tap(input.Right)
	f.requested(t, "puzzle/")
	close(platform) // the answer for a category that was left
	r.rest()
	r.tap(input.Down, input.OK, input.OK)
	r.quiet()
	pressed := time.Now()
	close(puzzle)
	r.rest()
	r.sendAt(pressed, input.OK, input.OK) // the first leads to the games, the second is too old for them
	r.quiet()
	r.ok()
	r.expect("open puzzle0")
	r.press(input.Action{Kind: input.Back})
	r.turn(input.Back)
	r.tap(input.Left)
	r.enters("platform0")
	r.finish()
}

// Fast presses ask only for the category where they end.
func TestFastTurnsAskOnce(t *testing.T) {
	f := testGroups(60, 20, 9, 30, 40)
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Right, input.Right, input.Right, input.Right)
	f.requested(t, "extras/")
	r.enters("extras0")
	if got := f.requests(); got[len(got)-1] != "extras/" || len(got) > 3 {
		t.Errorf("requests: %q", got)
	}
	r.finish()
}

func TestOldServiceKeepsItsGrid(t *testing.T) {
	for name, fails := range map[string]map[string]error{"no categories": {"": games.ErrNoRoute}, "no groups": {"all": games.ErrNoRoute}} {
		t.Run(name, func(t *testing.T) {
			f := testGroups(60, 20)
			f.fails = fails
			r := startGroups(t, f)
			r.expect("list gba")
			r.selects("first")
			r.finish() // and Back leaves the grid at once
		})
	}
}

// The player returns to a game in the third part, also after leaving the console.
func TestConsoleRemembersItsPlaces(t *testing.T) {
	f := testGroups(200, 100)
	r := startShelfOf(t, f)
	open := func() {
		r.tap()
		r.page(input.OK)
		r.rest()
	}
	open()
	r.tap(input.Right)
	f.requested(t, "platform/")
	r.rest()
	r.tap(input.Down)
	for range 9 {
		r.tap(input.Down)
		r.rest()
	}
	r.tap(input.Right, input.Right)
	r.selects("platform65")
	r.turn(input.Back)
	r.tap(input.Left, input.Down, input.Right)
	r.selects("all1")
	r.turn(input.Back)
	r.tap(input.Right)
	r.turn(input.Back)
	r.rest()
	open()
	r.tap(input.Down)
	r.selects("platform65")
	r.turn(input.Back)
	r.tap(input.Left)
	r.rest()
	r.enters("all1")
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func startShelfOf(t *testing.T, f groupFixture) eventRun {
	t.Helper()
	g := testGames(t, f.extrasFixture)
	g.catalog, g.memory = f, &gameMemory{}
	r := startShelf(t, f.shelfFixture, shelfOptions{root: g.consoles})
	r.rest()
	r.tap(input.Right) // to the Game Boy Advance
	return r
}

// The library changed on the service, so its cursor is worth nothing.
func TestChangedListStartsAgain(t *testing.T) {
	f := testGroups(150)
	r := startGroups(t, f)
	r.rest()
	f.change(func(s *groupState) { s.epoch++ })
	for range 5 {
		r.tap(input.Down)
	}
	f.requested(t, "all/1-48")
	r.rest()
	r.selects("all35")
	for range 3 {
		r.tap(input.Down)
		r.rest()
	}
	r.selects("all56")
	if got := f.requests(); !slices.Equal(got[:4], []string{"all/", "all/0-48", "all/", "all/1-48"}) {
		t.Errorf("requests: %q", got)
	}
	r.finish()
}

func TestCategoryWithoutAnswer(t *testing.T) {
	f := testGroups(60, 20)
	f.fails["platform"] = errors.New("Cannot reach the games service")
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Right)
	waitFor(t, "the reason", func() bool { return r.tells("Cannot reach the games service") })
	r.tap(input.Down)
	r.quiet()
	f.change(func(s *groupState) { delete(s.fails, "platform") })
	r.tap(input.OK)
	waitFor(t, "the count", func() bool { return r.tells("20 games") })
	r.enters("platform0")
	r.finish()
}

func TestSmallConsoles(t *testing.T) {
	t.Run("empty category", func(t *testing.T) {
		f := testGroups(60, 0)
		r := startGroups(t, f)
		r.rest()
		r.tap(input.Right)
		f.requested(t, "platform/")
		r.rest()
		r.tap(input.Down, input.OK)
		r.quiet()
		r.tap(input.Left)
		r.enters("all0")
		r.finish()
	})
	t.Run("one category", func(t *testing.T) {
		r := startGroups(t, testGroups(9))
		r.rest()
		r.selects("all0")
		r.finish()
	})
	t.Run("no games", func(t *testing.T) {
		r := startGroups(t, testGroups(0))
		r.rest()
		r.tap(input.OK)
		r.quiet()
		r.finish()
	})
}

// tells says that a line stands below the title of a category.
func (r eventRun) tells(line string) bool {
	for _, ink := range [...]struct{ note bool }{{true}, {false}} {
		colour := theme.EventMuted
		if ink.note {
			colour = theme.EventNote
		}
		if r.writtenIn(theme.SummarySize, theme.EventMetaY+theme.EventTitleLead, theme.GameGroupTop, theme.Left, colour, line) {
			return true
		}
	}
	return false
}
