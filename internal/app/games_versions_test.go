package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	noSave  = "This version has no save yet"
	hasSave = "From your in-game save"
)

var errOffline = errors.New("The host is offline")

var played = testNow.Add(-26 * time.Hour)

// fileVersions are the files of all0, with the American one first.
func fileVersions(labels ...string) games.Versions {
	list := games.Versions{Start: "all0", Known: true}
	for i, label := range labels {
		id := "all0"
		if i > 0 {
			id = fmt.Sprint("all0v", i)
		}
		list.List = append(list.List, games.Version{Default: i == 0,
			Game: games.Game{ID: id, SystemID: "gba", Title: "A All games 0", FullTitle: "A All games 0 (" + label + ")", Version: label}})
	}
	return list
}

func versionsFixture(list games.Versions) groupFixture {
	f := testGroups(60)
	f.versions = map[string]games.Versions{}
	for _, version := range list.List {
		f.versions[version.ID] = list
	}
	return f
}

// open opens all0 from the grid of the only category.
func startVersions(t *testing.T, f groupFixture) eventRun {
	t.Helper()
	r := startGroups(t, f)
	r.rest()
	r.turn(input.OK)
	return r
}

// card waits for the page that says this about the save.
func (r eventRun) card(save string) {
	r.t.Helper()
	waitFor(r.t, "the card of Start", func() bool {
		return r.writtenAt(theme.GamePageCards+theme.EventCardHeight/2, theme.GamePageCards+theme.EventCardHeight, theme.Left+theme.EventCardTextLeft, theme.EventMuted, save)
	})
	r.tap()
}

// notice waits for an error on a list.
func (r eventRun) notice(text string) {
	r.t.Helper()
	waitFor(r.t, text, func() bool {
		return r.writtenAt(theme.GameListLineTop, theme.GameListTop+theme.GameListRow, theme.Left, theme.Pending, text)
	})
	r.tap()
}

func (r eventRun) starts(id, save string) {
	r.t.Helper()
	r.card(save)
	r.ok()
	r.expect("launch " + id + " auto ")
}

// The save is on the European file and the American one is the default. Start
// must never begin an empty game.
func TestSaveOnAnotherVersionStartsThatOne(t *testing.T) {
	list := fileVersions("USA", "Europe", "Japan")
	list.Start, list.List[1].Save = "all0v1", played
	f := versionsFixture(list)
	hold := make(chan struct{})
	f.holdFile = hold
	r := startVersions(t, f)
	r.tap(input.OK, input.OK) // nobody knows yet where the save is
	r.quiet()
	pressed := time.Now()
	close(hold)
	r.rest()
	r.sendAt(pressed, input.OK)
	r.quiet()
	r.starts("all0v1", hasSave)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, file := range f.files {
		if !strings.HasSuffix(file, " all0v1") {
			t.Error("a lookup for another file:", file)
		}
	}
	if len(f.files) < 3 {
		t.Error("lookups:", f.files)
	}
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// Without that answer the page offers no start on a guess.
func TestNoStartWithoutTheVersions(t *testing.T) {
	list := fileVersions("USA", "Europe")
	list.Start, list.List[1].Save = "all0v1", played
	f := versionsFixture(list)
	f.failFile = errOffline
	r := startVersions(t, f)
	r.notice(errOffline.Error())
	f.change(func(s *groupState) { s.failFile = nil })
	r.ok() // Retry
	r.quiet()
	r.starts("all0v1", hasSave)
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// An older service can also take the route away again.
func TestNoStartWithoutTheRoute(t *testing.T) {
	list := fileVersions("USA", "Europe")
	list.Start, list.List[1].Save = "all0v1", played
	f := versionsFixture(list)
	f.failFile = games.ErrNoRoute
	r := startVersions(t, f)
	r.notice("Could not look for your save")
	f.change(func(s *groupState) { s.failFile = nil })
	r.ok() // Retry
	r.quiet()
	r.starts("all0v1", hasSave)
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// The list can be from before another file joined the game, and that one can
// have the save.
func TestGameThatHadOneVersion(t *testing.T) {
	f := versionsFixture(fileVersions("USA"))
	r := startGroups(t, f)
	r.rest()
	list, hold := fileVersions("USA", "Europe"), make(chan struct{})
	list.Start, list.List[1].Save = "all0v1", played
	f.change(func(s *groupState) { s.versions["all0"], s.versions["all0v1"], s.holdFile = list, list, hold })
	r.turn(input.OK)
	r.tap(input.OK)
	r.quiet()
	close(hold)
	r.starts("all0v1", hasSave)
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// The game may have saved, so what the page knew of saves is worth nothing.
func TestSavesAfterAGameAreNotKnown(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe"))
	r := startVersions(t, f)
	r.card(noSave)
	r.rest()
	hold := make(chan struct{})
	f.change(func(s *groupState) { s.holdFile, s.failFile = hold, errOffline })
	r.ok()
	r.expect("launch all0 auto ")
	r.card("Looking at your saves")
	r.tap(input.Up, input.OK) // nothing of that is on screen
	close(hold)
	r.card("Your saves could not be read")
	hold = make(chan struct{})
	f.change(func(s *groupState) { s.holdFile, s.failFile = hold, nil })
	r.tap(input.Up)
	r.turn(input.OK)
	r.rest()
	for row := range 2 {
		top := theme.GameListTop + row*theme.GameListRow + theme.GameListWhen
		for _, old := range []string{"No save yet", "Default version. No save yet"} {
			if r.writtenAt(top, top+1, theme.Left+theme.GameListTextLeft, theme.EventMuted, old) {
				t.Error("an old answer says", old)
			}
		}
	}
	r.ok()
	r.expect("choose all0")
	r.card("Looking for your save")
	list := fileVersions("USA", "Europe")
	list.List[0].Save, list.List[0].Chosen = played, true
	f.change(func(s *groupState) { s.versions["all0"], s.versions["all0v1"] = list, list })
	close(hold)
	r.starts("all0", hasSave)
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// The lookup on the way back from a list ends early, and must take no cards from the page.
func TestBackFromVersionsDuringALookup(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe"))
	f.checkpoints = fullExtras().checkpoints
	r := startVersions(t, f)
	r.card(noSave)
	r.rest()
	r.tap(input.Right)
	r.turn(input.OK) // the checkpoints
	r.rest()
	hold := make(chan struct{})
	f.change(func(s *groupState) { s.holdPoints = hold })
	r.turn(input.Back)
	r.rest()
	r.tap(input.Up)
	for range 2 {
		r.turn(input.OK)
		r.rest()
		r.turn(input.Back)
		r.rest()
	}
	r.turn(input.OK) // the button still has the focus
	r.tap(input.Down)
	r.ok()
	r.expect("choose all0v1")
	close(hold)
	r.rest()
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// The row comes on screen with the arrow, so an OK of that moment cannot mean it.
func TestOKOnAVersionThatWasHidden(t *testing.T) {
	r := startVersions(t, versionsFixture(fileVersions("A", "B", "C", "D", "E", "F", "G", "H")))
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.tap(input.Down, input.Down, input.Down, input.Down)
	r.rest()
	r.sendAt(time.Now(), input.Down, input.OK)
	r.quiet()
	r.sendAt(time.Now(), input.Down, input.Down) // arrows go on
	r.rest()
	r.ok()
	r.expect("choose all0v7")
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func TestOKOnAGameThatWasHidden(t *testing.T) {
	f := testGroups(60)
	r := startGroups(t, f)
	r.rest()
	r.sendAt(time.Now(), input.Down, input.OK) // the second line was there
	r.expect("open all7")
	r.card(hasSave)
	r.rest()
	r.turn(input.Back)
	r.rest()
	r.sendAt(time.Now(), input.Down, input.OK)
	r.quiet()
	r.selects("all14")
	r.finish()
}

// A choice goes on after Home. What follows waits for it, so the last one wins.
func TestChoicesGoInOrder(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe", "Japan"))
	hold := make(chan struct{})
	f.holdChoice = hold
	r := startVersions(t, f)
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.tap(input.Down)
	r.ok()
	r.expect("choose all0v1")
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
	lookups := func() int { f.mu.Lock(); defer f.mu.Unlock(); return f.lookups }
	before := lookups()
	r = startVersions(t, f)
	r.rest()
	r.turn(input.Back) // stays free
	r.rest()
	r.turn(input.OK)
	r.quiet()
	if lookups() != before {
		t.Error("the versions were read while a choice was on its way")
	}
	f.change(func(s *groupState) { s.holdChoice = nil })
	close(hold)
	r.card(noSave)
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.tap(input.Down)
	r.ok()
	r.expect("choose all0v2")
	r.starts("all0v2", noSave)
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func TestChoosingAVersion(t *testing.T) {
	list := fileVersions("USA", "Europe", "Japan")
	list.List[0].Save = played
	f := versionsFixture(list)
	r := startVersions(t, f)
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.tap(input.Down, input.Down)
	r.ok()
	r.expect("choose all0v2")
	r.quiet() // it starts nothing
	r.starts("all0v2", noSave)
	r.rest()
	// The game keeps it on the next visit.
	r.turn(input.Back)
	r.rest()
	r.turn(input.OK)
	r.starts("all0v2", noSave)
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func TestChoiceThatFails(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe", "Japan"))
	f.refuse = errOffline
	r := startVersions(t, f)
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.tap(input.Down)
	r.ok()
	r.expect("choose all0v1")
	r.notice(errOffline.Error())
	r.quiet()
	f.change(func(s *groupState) { s.refuse = nil })
	r.rest()
	r.ok() // the same row still has the focus
	r.expect("choose all0v1")
	r.card(noSave)
	f.change(func(s *groupState) { s.refuse = errOffline })
	r.tap(input.Up)
	r.turn(input.OK)
	r.tap(input.Down)
	r.ok()
	r.expect("choose all0v2")
	r.notice(errOffline.Error())
	r.turn(input.Back)
	r.tap(input.Down)
	r.starts("all0v1", noSave) // nothing changed
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func TestHundredVersions(t *testing.T) {
	labels := make([]string, 100)
	for i := range labels {
		labels[i] = fmt.Sprint("USA, revision ", i)
	}
	list := fileVersions(labels...)
	list.Known = false
	r := startVersions(t, versionsFixture(list))
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	for range 120 {
		r.tap(input.Down)
	}
	r.ok()
	r.expect("choose all0v99")
	r.starts("all0v99", "Your saves could not be read")
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// The extras add cards while the button above them has the focus.
func TestVersionButtonKeepsTheFocus(t *testing.T) {
	list := fileVersions("USA", "Europe")
	f := versionsFixture(list)
	f.extrasFixture.checkpoints, f.extrasFixture.eventSave = fullExtras().checkpoints, true
	f.slow = true
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	game := list.List[0].Game
	page := g.startPage(game, games.MainSave, nil, gameExtras{looking: true, versions: &list}, nil)
	if len(page.entries) != 2 || page.entries[1].key != versionsKey || !page.game.HasVersions() {
		t.Fatalf("%+v", page.entries)
	}
	more := g.startPage(game, games.MainSave, nil, gameExtras{versions: &list, eventSave: true, checkpoints: f.checkpoints}, nil)
	before, after := page.things()[1], more.things()[len(more.entries)-1]
	if before != after {
		t.Errorf("the button moved for the keys: %+v %+v", before, after)
	}
}

func TestWhatThePageSaysOfSaves(t *testing.T) {
	g := testGames(t, testExtras())
	g.now = func() time.Time { return testNow }
	say := func(change func(*games.Versions), at int) (start, note, button string, rows []string) {
		list := fileVersions("USA", "Europe", "Japan")
		change(&list)
		game := games.Game{ID: "all0", SystemID: "gba", Title: "A All games 0"}
		game = fileOf(list, list.List[at].ID, game)
		page := g.startPage(game, games.MainSave, nil, gameExtras{versions: &list}, nil)
		if len(page.entries) != len(page.game.Items)+1 || page.entries[0].target != game.ID {
			t.Errorf("entries %+v", page.entries)
		}
		for _, item := range g.visiting(game, nil).versionsPage(list, game, nil, nil).game.Items {
			rows = append(rows, strings.TrimSpace(item.Name+": "+item.Detail+" "+item.Mark))
		}
		return page.game.Items[0].Detail, page.game.Note, page.game.Version + ", " + page.game.Versions, rows
	}
	for name, test := range map[string]struct {
		change      func(*games.Versions)
		at          int
		start, note string
		rows        []string
	}{
		"own save": {func(l *games.Versions) { l.List[0].Save = played }, 0, "From your in-game save", "",
			[]string{"USA: Save from yesterday 10:00. Default version Chosen", "Europe: No save yet", "Japan: No save yet"}},
		"elsewhere": {func(l *games.Versions) {
			l.List[1].Save, l.List[2].Save = played, played.Add(-time.Hour)
			l.List[2].Title = "Sora"
		}, 0, "This version has no save yet", "Your save is in another version: Europe",
			[]string{"USA: Default version Chosen", "Europe: Save from yesterday 10:00", "Japan: Save from yesterday 09:00. Called Sora"}},
		"checkpoint": {func(l *games.Versions) { l.List[0].Checkpoint, l.List[1].Save = played, played }, 0, "This version has no in-game save yet", "",
			[]string{"USA: Checkpoint from yesterday 10:00. Default version Chosen", "Europe: Save from yesterday 10:00", "Japan: No save yet"}},
		"nothing": {func(*games.Versions) {}, 1, "This version has no save yet", "", []string{"USA: Default version", "Europe: No save yet Chosen", "Japan: No save yet"}},
		"unknown": {func(l *games.Versions) { l.Known = false }, 1, "Your saves could not be read", "Your saves could not be read. Another version can have one.",
			[]string{"USA: Default version", "Europe:  Chosen", "Japan:"}},
	} {
		start, note, button, rows := say(test.change, test.at)
		if start != test.start || note != test.note || !slices.Equal(rows, test.rows) || !strings.HasSuffix(button, ", 3 versions") {
			t.Errorf("%s: %q, %q, %q, %q", name, start, note, button, rows)
		}
		if name == "unknown" && strings.Contains(strings.ToLower(fmt.Sprint(start, note, rows)), "no save") {
			t.Error("unknown saves pass for none")
		}
	}
}

// A later answer that fails must not leave the times of before the game.
func TestOldSaveTimesAreNotTrusted(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe"))
	f.failFile = games.ErrHostOffline
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	list := f.versions["all0"]
	found := g.extras(t.Context(), games.Game{ID: "all0", SystemID: "gba"}, games.MainSave, gameExtras{versions: &list})
	if found.versions == nil || found.versions.Known || !found.missed || !list.Known {
		t.Errorf("%+v", found)
	}
}

// A game can start while the first lookup is on its way. The answer from before
// it then counts no more.
func TestGameBeforeTheFirstLookup(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe"))
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	list := f.versions["all0"]
	page := g.lookup(list.List[0].Game, games.MainSave, nil, gameExtras{looking: true, versions: &list, asked: true}, nil)
	if page.show.entries[0].row.Detail != noSave {
		t.Fatal(page.show.entries[0].row.Detail)
	}
	if old := page.show.outdate(); old.entries[0].row.Detail != "Looking for your save" {
		t.Error("the old answer still counts")
	}
	if _, err := page.loader(t.Context()); err != nil || f.lookups != 1 {
		t.Error(f.lookups, "lookups after the game", err)
	}
}

func TestRecentGameKeepsItsFile(t *testing.T) {
	list := fileVersions("USA", "Europe")
	list.List[0].Save = played
	f := versionsFixture(list)
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	library := gameLibrary{gamesScreen: g, labels: map[string]string{"gba": "Game Boy Advance"}}
	page := library.home()
	library.addRecent(&page, historyOf(f), []games.Game{{ID: "all0v1", SystemID: "gba", Title: "A All games 0", FullTitle: "A All games 0 (Europe) (En,Fr) (Rev 1)", Save: games.MainSave}})
	if got := page.gameHome.Rows[0][0].Detail; got != "Game Boy Advance, Europe, revision 1" {
		t.Error(got)
	}
	opened := choicePage(t, page.entries[1].play(t.Context(), nil, nil))
	if opened.entries[0].target != "all0v1" {
		t.Error("another file starts:", opened.entries[0].target)
	}
	if note := opened.game.Note; note != "Your save is in another version: USA" {
		t.Error("note:", note)
	}
}

func historyOf(f groupFixture) games.RecentCatalog { return recentStub{f} }

type recentStub struct{ groupFixture }

func (recentStub) Recent(context.Context) ([]games.Game, error) { return nil, nil }

func TestVersionLabel(t *testing.T) {
	for full, want := range map[string]string{
		"Sky Pebble": "", "Sky Pebble (USA)": "USA", "Sky Pebble (USA, Europe) (Rev 2)": "USA and Europe, revision 2",
		"Sky Pebble (Europe) (En,Fr,De)": "Europe", "Sky Pebble (Japan) (Beta)": "Japan, Beta",
	} {
		if got := versionLabel(games.Game{FullTitle: full}); got != want {
			t.Errorf("%s: %q", full, got)
		}
	}
}
