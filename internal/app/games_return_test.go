package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// stream is a Moonlight that runs until something stops it.
type stream struct {
	began, ended chan string
}

func longStream(t *testing.T) (*games.Client, stream) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s := stream{make(chan string, 20), make(chan string, 20)}
	client, err := games.New(games.Options{Host: "wolf", Executable: path, StreamHandoff: func(_ display.Picture, run func() error) error {
		s.began <- "stream"
		defer func() { s.ended <- "stream" }()
		return run()
	}})
	if err != nil {
		t.Fatal(err)
	}
	return client, s
}

const inGame, inEvent = "From your in-game save", "From the event save"

// Home during a game leads to the page of that game, where its saves are read
// again. From a list of checkpoints that is one page back.
func TestHomeDuringAGameGoesToItsPage(t *testing.T) {
	f := fullExtras()
	f.eventSave = true
	f.eventPoints = []games.Checkpoint{autoPoint(3)}
	for name, tc := range map[string]struct {
		path          func(r eventRun) // to the card or row that starts
		launch, again string
		save          string
		reads         []string
		levels        int // of Back to the list with the game
		focus         input.Kind
	}{
		"page": {func(eventRun) {}, "launch g auto ", "launch g auto ", inGame, []string{"checkpoints"}, 1, input.Left},
		"checkpoint": {func(r eventRun) { r.tap(input.Right); r.page(input.OK); r.expect("checkpoints"); r.rest() },
			"launch g auto a", "launch g auto ", inGame, []string{"checkpoints"}, 1, input.Left},
		"event save": {func(r eventRun) {
			r.tap(input.Right, input.Right)
			r.page(input.OK)
			r.expect("checkpoints event")
			r.startCard(inEvent)
			r.rest()
		},
			"launch g auto  event", "launch g auto  event", inEvent, []string{"checkpoints event"}, 2, input.Left},
		"checkpoint of the event save": {func(r eventRun) {
			r.tap(input.Right, input.Right)
			r.page(input.OK)
			r.expect("checkpoints event")
			r.startCard(inEvent)
			r.rest()
			r.tap(input.Right)
			r.page(input.OK)
			r.expect("checkpoints event")
			r.rest()
		}, "launch g auto p3 event", "launch g auto  event", inEvent, []string{"checkpoints event"}, 2, input.Left},
	} {
		t.Run(name, func(t *testing.T) {
			g := testGames(t, f)
			var s stream
			g.client, s = longStream(t)
			r := startVisit(t, f, f, visitOptions{games: &g})
			r.page(input.OK)
			r.expect("checkpoints")
			r.startCard(inGame)
			r.rest()
			tc.path(r)
			for range 2 {
				r.ok()
				r.expect(tc.launch)
				assertReceived(t, s.began, "stream")
				// The button of the controller never ends a game.
				r.actions <- input.Action{Kind: input.Home, Source: input.ControllerMode}
				r.quiet()
				r.actions <- input.Action{Kind: input.Home}
				assertReceived(t, s.ended, "stream")
				r.expect(tc.reads...)
				r.startCard(tc.save)
				r.rest()
				r.tap(tc.focus)
				tc.launch = tc.again
			}
			select {
			case <-r.home:
				t.Fatal("Home left the games")
			default:
			}
			r.sendAt(time.Now(), input.Back)
			for range tc.levels - 1 {
				r.expect("checkpoints")
				r.rest()
				r.sendAt(time.Now(), input.Back)
			}
			r.rest()
			r.finish()
		})
	}
}

// Stop keeps its place in the list of checkpoints.
func TestStopDuringAGameKeepsThePlace(t *testing.T) {
	f := fullExtras()
	g := testGames(t, f)
	var s stream
	g.client, s = longStream(t)
	r := startVisit(t, f, f, visitOptions{games: &g})
	r.page(input.OK)
	r.expect("checkpoints")
	r.rest()
	r.tap(input.Right)
	r.page(input.OK)
	r.expect("checkpoints")
	r.rest()
	r.ok()
	r.expect("launch g auto a")
	assertReceived(t, s.began, "stream")
	r.actions <- input.Action{Kind: input.Stop}
	r.expect("checkpoints")
	r.rowsBack()
	r.focusOnRow(0)
	r.ok()
	r.expect("launch g auto a")
	r.actions <- input.Action{Kind: input.Stop}
	r.expect("checkpoints")
	r.rest()
	r.finishAll()
}

// From the start page and from a category the way back stays the same too.
func TestHomeDuringAGameKeepsTheWayBack(t *testing.T) {
	t.Run("recently played", func(t *testing.T) {
		f := testShelf(3)
		g := testGames(t, f.extrasFixture)
		g.catalog = f
		var s stream
		g.client, s = longStream(t)
		r := startShelf(t, f, shelfOptions{root: g.consoles})
		r.tap(input.Right)
		id := (*f.list)[1].ID
		r.playAndGoHome(s, "launch "+id+" auto ")
		r.rest()
		r.sendAt(time.Now(), input.Back)
		r.rest()
		r.finishAll()
	})
	t.Run("category", func(t *testing.T) {
		f := testGroups(60)
		g := testGames(t, f.extrasFixture)
		g.catalog, g.memory = f, &gameMemory{}
		var s stream
		g.client, s = longStream(t)
		library := gameLibrary{gamesScreen: g, labels: map[string]string{"gba": "Game Boy Advance"}, counts: map[string]int{"gba": 900}, names: []string{"Game Boy Advance"}}
		r := startShelf(t, f.shelfFixture, shelfOptions{root: library.browse("gba")})
		r.rest()
		r.playAndGoHome(s, "launch all0 auto ")
		r.sendAt(time.Now(), input.Back)
		r.rest()
		r.selects("all0")
		r.finishAll()
	})
	t.Run("search", func(t *testing.T) {
		f := testList(30, 10)
		f.names[7] = "Tide"
		f.covers = func(string) ([]byte, error) { return plainCover(theme.EventCard), nil }
		library := f.library(t)
		var s stream
		library.client, s = longStream(t)
		r := startShelf(t, f.shelfFixture, shelfOptions{root: library.search("gba").open})
		r.write("ti")
		f.requested(t, "ti/")
		r.rest()
		r.tap(input.Right)
		r.playAndGoHome(s, "")
		r.sendAt(time.Now(), input.Back)
		r.rest()
		r.ok()
		r.startCard(inGame) // the same match still has the focus
		r.finishAll()
	})
}

// playAndGoHome opens the game with the focus, starts it and presses Home.
func (r eventRun) playAndGoHome(s stream, launch string) {
	r.t.Helper()
	r.ok()
	r.startCard(inGame)
	r.rest()
	for len(r.calls) > 0 {
		<-r.calls
	}
	r.ok()
	if launch != "" {
		r.expect(launch)
	}
	<-s.began
	r.actions <- input.Action{Kind: input.Home}
	<-s.ended
	r.startCard(inGame)
	r.rest()
	select {
	case <-r.home:
		r.t.Fatal("Home left the games")
	default:
	}
}

// startCard waits for the page with this on Start. The page of an event save
// has it one row lower.
func (r eventRun) startCard(save string) {
	r.t.Helper()
	top := theme.GamePageCards
	if save == inEvent {
		top += theme.GamePageRow
	}
	waitFor(r.t, "the card of Start", func() bool {
		return r.writtenAt(top+theme.EventCardHeight/2, top+theme.EventCardHeight, theme.Left+theme.EventCardTextLeft, theme.EventMuted, save)
	})
	r.tap()
}
