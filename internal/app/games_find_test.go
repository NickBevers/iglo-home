package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
)

func (f groupFixture) library(t *testing.T) gameLibrary {
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	return gameLibrary{gamesScreen: g, labels: map[string]string{"gba": "Game Boy Advance"}}
}

// The service also finds games by a name from another country.
func TestSearchFindsGroups(t *testing.T) {
	f := versionsFixture(fileVersions("USA", "Europe"))
	f.found = func(string) []games.Game {
		return []games.Game{{ID: "all0", SystemID: "gba", Title: "Star Pebble", FullTitle: "Star Pebble (USA)", Versions: 2, Version: "USA"},
			{ID: "beta", SystemID: "gba", Title: "Star Pebble Zero", FullTitle: "Star Pebble Zero (Beta)", Versions: 1, Version: "Beta"}}
	}
	page, err := f.library(t).find("", "hoshi")(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	items := page.gameHome.Rows[gamehome.Matches]
	if len(items) != 2 || items[0].Title != "Star Pebble" || items[0].Note != "2 versions" || items[1].Note != "Search: hoshi" || len(page.entries) != 3 {
		t.Fatalf("%+v", items)
	}
	// Two versions wait for the answer that says where the save is.
	opened := choicePage(t, page.entries[1].play(t.Context(), nil, nil))
	if opened.refreshLoader == nil || opened.entries[0].target != "all0" {
		t.Errorf("%+v", opened.entries)
	}
	if got := f.requests(); !slices.Equal(got, []string{"?hoshi/"}) {
		t.Errorf("requests: %q", got)
	}
}

// The matches of an old library go, and the query is asked again.
func TestSearchInAChangedLibrary(t *testing.T) {
	f := testGroups(60)
	f.size = 10
	name := "old"
	f.found = func(string) (list []games.Game) {
		for i := range 30 {
			list = append(list, games.Game{ID: fmt.Sprint(name, i), SystemID: "gba", Title: fmt.Sprint(name, i), Versions: 1, Version: "USA"})
		}
		return list
	}
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Up, input.Up)
	r.turn(input.OK)
	r.actions <- input.Action{Kind: input.Text, Text: "x"}
	f.requested(t, "?x/")
	r.rest()
	f.change(func(s *groupState) { s.epoch++; name = "new" })
	r.tap(input.Down, input.Down, input.Down, input.Down, input.Down)
	f.requested(t, "?x/1-10")
	r.rest()
	r.selects("new0")
	if got := f.requests(); !slices.Contains(got, "?x/0-10") {
		t.Errorf("requests: %q", got)
	}
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func TestSearchOfAnOldService(t *testing.T) {
	f := testGroups(60)
	f.fails[""] = games.ErrNoRoute
	page, err := f.library(t).find("gba", "fir")(t.Context())
	if err != nil || len(page.gameHome.Rows[gamehome.Matches]) != 1 {
		t.Fatal(page.gameHome, err)
	}
	assertReceived(t, f.calls, "list gba")
}

// Back leaves the search where it began.
func TestSearchReturnsToTheCategory(t *testing.T) {
	f := testGroups(60, 20)
	f.found = func(string) []games.Game {
		return []games.Game{{ID: "found", SystemID: "gba", Title: "Found", Versions: 1, Version: "USA"}}
	}
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Right)
	f.requested(t, "platform/")
	r.rest()
	r.tap(input.Up, input.Up)
	r.turn(input.OK)
	r.actions <- input.Action{Kind: input.Text, Text: "x"}
	f.requested(t, "?x/")
	r.rest()
	r.tap(input.Down, input.Down, input.Down, input.Down, input.Down)
	r.selects("found")
	r.tap(input.Back)
	r.turn(input.Back)
	r.rest()
	r.tap(input.Back) // out of the header, to Surprise me
	r.tap(input.Down)
	r.enters("platform0")
	r.finish()
}
