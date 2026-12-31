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

func TestOneVersionStartsAtOnce(t *testing.T) {
	f := versionsFixture(fileVersions("USA"))
	hold := make(chan struct{})
	f.holdFile = hold
	r := startVersions(t, f)
	r.starts("all0", hasSave)
	close(hold)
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
