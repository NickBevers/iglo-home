package app

import (
	"context"
	"errors"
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

// On a controller Home has to be held to end a game. On any page that does
// nothing more than the short press before it.
func TestHeldHome(t *testing.T) {
	f := fullExtras()
	g := testGames(t, f)
	var s stream
	g.client, s = longStream(t)
	r := startVisit(t, f, f, visitOptions{games: &g})
	r.page(input.OK)
	r.expect("checkpoints")
	r.startCard(inGame)
	r.rest()
	r.ok()
	r.expect("launch g auto ")
	assertReceived(t, s.began, "stream")
	r.actions <- input.Action{Kind: input.Home, Source: input.ControllerMode}
	r.quiet()
	if len(s.ended) != 0 {
		t.Fatal("a short press ended the game")
	}
	held := input.Action{Kind: input.HomeHeld, Source: input.ControllerMode}
	r.actions <- held
	assertReceived(t, s.ended, "stream")
	r.expect("checkpoints")
	r.startCard(inGame)
	r.rest()
	page := r.screen.Shown()
	r.actions <- held // from a second controller
	r.rest()
	if r.screen.Shown() != page {
		t.Error("the page was drawn again")
	}
	select {
	case <-r.home:
		t.Fatal("left the games")
	default:
	}
	r.finishAll()
}

// Back on the TV remote ends a game once, also when it is held, and stays on the
// page of that game.
func TestBackOnTheRemoteDuringAGame(t *testing.T) {
	f := fullExtras()
	g := testGames(t, f)
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	began, ended := make(chan string, 1), make(chan string, 1)
	var err error
	g.client, err = games.New(games.Options{Host: "wolf", Executable: path, StreamHandoff: func(picture display.Picture, run func() error) error {
		picture.Covered()
		began <- "stream"
		defer func() { ended <- "stream" }()
		return run()
	}})
	if err != nil {
		t.Fatal(err)
	}
	r := startVisit(t, f, f, visitOptions{games: &g})
	r.page(input.OK)
	r.expect("checkpoints")
	r.startCard(inGame)
	r.rest()
	r.ok()
	r.expect("launch g auto ")
	assertReceived(t, began, "stream")
	r.actions <- input.Action{Kind: input.Back}
	r.quiet()
	if len(ended) != 0 {
		t.Fatal("Back of a controller ended the game")
	}
	back := input.Action{Kind: input.Back, Source: input.CEC}
	r.actions <- back
	back.Repeat = true
	r.actions <- back
	assertReceived(t, ended, "stream")
	r.expect("checkpoints")
	r.startCard(inGame)
	r.rest()
	if !r.detailed(inGame) {
		t.Error("left the page of the game")
	}
	r.finishAll()
}

// The page says calmly that a connection was lost, and nothing after a normal
// end by the player or the host.
func TestLostConnection(t *testing.T) {
	for name, tc := range map[string]struct {
		log  string
		says bool
	}{
		"lost":   {"Received first video packet\nConnection terminated: -1\nQuit event received\n", true},
		"player": {"Received first video packet\nQuit event received\n", false},
		"host":   {"Received first video packet\nServer notified termination reason: 0x80030023\nConnection terminated: 0\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := fullExtras()
			g := testGames(t, f)
			path := filepath.Join(t.TempDir(), "moonlight-qt")
			if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '"+tc.log+"' >&2\n"), 0700); err != nil {
				t.Fatal(err)
			}
			var err error
			if g.client, err = games.New(games.Options{Host: "wolf", Executable: path}); err != nil {
				t.Fatal(err)
			}
			r := startVisit(t, f, f, visitOptions{games: &g})
			r.page(input.OK)
			r.expect("checkpoints")
			r.startCard(inGame)
			r.rest()
			r.ok()
			r.expect("launch g auto ", "checkpoints")
			r.startCard(inGame)
			r.rest()
			says := func() bool {
				return r.writtenIn(theme.SummarySize, theme.EventMetaY, theme.GamePageCards, theme.Left, theme.EventNote, streamLost)
			}
			if tc.says {
				waitFor(t, "that the connection was lost", says)
			} else if says() {
				t.Error("a normal end says that the connection was lost")
			}
			r.finishAll()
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

// A screen that is lost with the connection stays an error. No page can follow.
func TestLostConnectionAndScreen(t *testing.T) {
	g := testGames(t, fullExtras())
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'Received first video packet\nConnection terminated: -1\n' >&2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var err error
	g.client, err = games.New(games.Options{Host: "wolf", Executable: path, StreamHandoff: func(_ display.Picture, run func() error) error {
		return errors.Join(run(), display.ErrRestore)
	}})
	if err != nil {
		t.Fatal(err)
	}
	r := startVisit(t, fullExtras(), fullExtras(), visitOptions{games: &g})
	r.page(input.OK)
	r.startCard(inGame)
	r.rest()
	r.ok()
	select {
	case err := <-r.done:
		if !errors.Is(err, display.ErrRestore) {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("goes on without a screen")
	}
}

// The first picture can come while Back of the remote is on its way. It ends the
// game either way.
func TestBackAtTheFirstPicture(t *testing.T) {
	for n := range 40_000 {
		actions, ended := make(chan input.Action, 1), true
		_ = withMoonlight(t.Context(), actions, func(session context.Context, covered func()) error {
			actions <- input.Action{Kind: input.Back, Source: input.CEC}
			for began := time.Now(); time.Since(began) < time.Duration(n%4000); { // no sleep is this short
			}
			covered()
			select {
			case <-session.Done():
			case <-time.After(3 * time.Second):
				ended = false
			}
			return session.Err()
		})
		if !ended {
			t.Fatalf("Back did nothing in round %d", n)
		}
	}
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
		r.leavePage()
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
		r.leavePage()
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
		r.leavePage()
		r.ok()
		r.startCard(inGame) // the same match still has the focus
		r.finishAll()
	})
}

// leavePage goes back and waits until the page of the game is gone. A key from
// before that does not count on the page below it.
func (r eventRun) leavePage() {
	r.t.Helper()
	r.sendAt(time.Now(), input.Back)
	waitFor(r.t, "the page below", func() bool { return !r.detailed(inGame) })
	r.rest()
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
