package app

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// slowDisplay runs hook before a frame reaches the screen.
type slowDisplay struct {
	*eventDisplay
	hook func(*image.RGBA)
}

func (d *slowDisplay) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	d.hook(frame)
	return d.eventDisplay.Present(frame, regions...)
}

// The last picture still offers Cancel on the screen while it is drawn. A key
// from then has to count.
func TestCancelDuringTheLastPaint(t *testing.T) {
	for _, key := range []input.Kind{input.Back, input.Stop, input.Home} {
		f := testLive()
		f.released = make(chan string, 10)
		g := testGames(t, f.extrasFixture)
		var s stream
		g.client, s = longStream(t)
		g.catalog = f
		var pressed atomic.Bool
		var r eventRun
		actions := make(chan chan input.Action, 1)
		r = startVisit(t, f, f.extrasFixture, visitOptions{games: &g, wrap: func(d *eventDisplay) display.Display {
			return &slowDisplay{d, func(frame *image.RGBA) {
				if !pressed.Load() && writtenOn(t, frame, theme.EventMetaY, theme.GamePageCards, theme.Left+theme.EventNoteInset, theme.EventNote, "Save in the game before you stop.") {
					pressed.Store(true)
					keys := <-actions
					keys <- input.Action{Kind: key}
				}
			}}
		}})
		actions <- r.actions
		r.page(input.OK)
		r.startCard(inGame)
		r.rest()
		r.ok()
		r.expect("launch g auto ")
		if key == input.Home {
			r.left(true)
		} else {
			waitFor(t, "the key", pressed.Load)
			r.startCard(inGame)
			r.rest()
			r.finishAll()
		}
		waitFor(t, "the end of the reservation", func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.open == 0
		})
		if len(s.began) > 0 {
			t.Error("Moonlight started after", key)
		}
	}
}

// A screen that does not come back ends the app, whatever the player pressed.
func TestHomeDoesNotHideALostScreen(t *testing.T) {
	f := testLive()
	g := testGames(t, f.extrasFixture)
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	began := make(chan string, 1)
	client, err := games.New(games.Options{Host: "wolf", Executable: path, StreamHandoff: func(_ display.Picture, run func() error) error {
		began <- "stream"
		return errors.Join(run(), display.ErrRestore)
	}})
	if err != nil {
		t.Fatal(err)
	}
	g.client, g.catalog = client, f
	r := startVisit(t, f, f.extrasFixture, visitOptions{games: &g})
	r.page(input.OK)
	r.startCard(inGame)
	r.rest()
	r.ok()
	assertReceived(t, began, "stream")
	r.actions <- input.Action{Kind: input.Home}
	select {
	case err := <-r.done:
		if !errors.Is(err, display.ErrRestore) {
			t.Error(err)
		}
	case <-time.After(3 * time.Second):
		t.Error("goes on without a screen")
	}
}

// startCatalog opens the catalogue as c says, on a screen of its own.
func startCatalog(t *testing.T, c catalogContext, root catalogLoader, hook func(*image.RGBA)) eventRun {
	t.Helper()
	screen := &eventDisplay{catalogPaintDisplay: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 10000)}}
	r := eventRun{t: t, screen: screen.catalogPaintDisplay, shown: screen, actions: make(chan input.Action, 40), done: make(chan error, 1), home: make(chan bool, 1)}
	c.display, c.frame, c.actions = screen, image.NewRGBA(display.Bounds()), r.actions
	if hook != nil {
		c.display = &slowDisplay{screen, hook}
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go func() {
		home, err := c.run(ctx, "Games", root)
		r.home <- home
		r.done <- err
	}()
	return r
}

// onePage is a game with only Start on it.
func onePage(g gamesScreen, change func(*catalogPage)) catalogLoader {
	return func(context.Context) (catalogPage, error) {
		visit := &gameVisit{Subject: gamepage.Subject{Title: "Harbor", Console: "Game Boy", Look: gamescene.LookOf(gamescene.PlaceOf("gb"), gamescene.Page)}}
		page := catalogPage{title: "Harbor", reloadOnReturn: true, game: &gamePage{State: gamepage.State{Subject: &visit.Subject}, visit: visit}}
		page.putStart("save", gamepage.Item{Icon: gamescene.StartIcon, Name: "Start", Detail: inGame, Action: "Start"},
			&gameStart{g: g, game: games.Game{ID: "g"}, options: func() games.LaunchOptions { return games.LaunchOptions{AutoSave: true} }})
		if change != nil {
			change(&page)
		}
		return page, nil
	}
}

// A page asks for more after it came on screen. When a start failed before
// that, the answer belongs to a page that is under the problem.
func TestRefreshStaysWithItsPage(t *testing.T) {
	const later = 700 * time.Millisecond
	loads := new(atomic.Int32)
	load := onePage(gamesScreen{}, func(page *catalogPage) { page.refresh = later })
	r := startCatalog(t, catalogContext{}, func(ctx context.Context) (catalogPage, error) { loads.Add(1); return load(ctx) }, nil)
	r.startCard(inGame)
	r.ok()
	r.waitProblem("This TV has no streaming host")
	time.Sleep(later + 200*time.Millisecond)
	if !r.problem("This TV has no streaming host") || loads.Load() != 1 {
		t.Error("the problem went away by itself, loads:", loads.Load())
	}
	r.finishAll()
}

// A Wolf app shares the host with the games, so it waits for its turn too.
func TestWolfAppWaitsForTheLastGame(t *testing.T) {
	r, g := newWolf(t, map[string]string{"stays": ""})
	g.turn <- struct{}{} // a reservation that still ends
	r = startPages(t, r, g.wolfWaits(), g.wolfApps)
	r.wait("Desktop")
	r.ok()
	time.Sleep(theme.GameStartWait + 300*time.Millisecond)
	if r.count("stream") != 0 {
		t.Fatal("started beside a reservation")
	}
	if !r.headline("Closing the last game first") {
		t.Error("does not say what it waits for")
	}
	r.actions <- input.Action{Kind: input.Back}
	waitFor(t, "the apps again", func() bool { return !r.headline("Closing the last game first") })
	r.wait("Desktop")
	r.ok()
	r.quiet()
	<-g.turn
	waitFor(t, "the stream", func() bool { return r.count("stream") == 1 })
	r.actions <- input.Action{Kind: input.Home}
	r.wait("Desktop")
	select {
	case g.turn <- struct{}{}:
	case <-time.After(3 * time.Second):
		t.Error("the app keeps its turn")
	}
	r.finishAll()
}

// What the page knows of the saves is old after each run of Moonlight, and
// still good when none ran.
func TestFailedGameMakesTheSavesOld(t *testing.T) {
	for name, tc := range map[string]struct {
		cause    error
		headline string
		want     int32
	}{
		"crash":   {nil, "The game stopped by itself", 1},
		"refused": {games.ErrSessionBusy, "Another game is still open", 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := testLive()
			f.starts = tc.cause
			g := testGames(t, f.extrasFixture)
			w, _ := newWolf(t, map[string]string{"streamcode": "3", "streamfails": ""})
			var err error
			if g.client, err = games.New(games.Options{Host: "wolf", Executable: filepath.Join(w.dir, "moonlight-qt")}); err != nil {
				t.Fatal(err)
			}
			g.catalog = f
			var old atomic.Int32
			load := onePage(g, func(page *catalogPage) {
				known := *page
				page.outdate = func() catalogPage { old.Add(1); return known }
			})
			r := startCatalog(t, catalogContext{}, load, nil)
			r.startCard(inGame)
			r.ok()
			r.waitProblem(tc.headline)
			if old.Load() != tc.want {
				t.Errorf("made old %d times. Want %d", old.Load(), tc.want)
			}
			r.finishAll()
		})
	}
}

// Stop belongs to the start, and never to the music behind it.
func TestStopDuringAFailingStart(t *testing.T) {
	for range 8 {
		f := testLive()
		f.starts = games.ErrSessionBusy
		g := testGames(t, f.extrasFixture)
		g.catalog = f
		music := make(chan input.Kind, 10)
		control := func(_ context.Context, kind input.Kind) error { music <- kind; return nil }
		var armed atomic.Bool
		held, open := make(chan struct{}), make(chan struct{})
		r := startCatalog(t, catalogContext{control: control}, onePage(g, nil), func(*image.RGBA) {
			if armed.CompareAndSwap(true, false) {
				close(held)
				<-open
			}
		})
		r.startCard(inGame)
		r.rest()
		armed.Store(true)
		r.ok()
		<-held // the page says Starting, and the loop waits for the screen
		assertReceived(t, f.calls, "launch g auto ")
		time.Sleep(30 * time.Millisecond) // the refusal is there
		r.actions <- input.Action{Kind: input.Stop}
		close(open)
		r.startCard(inGame)
		r.rest()
		if len(music) > 0 {
			t.Fatal("stopped the music")
		}
		r.finishAll()
	}
}

func TestStopEndsAListOfApps(t *testing.T) {
	music := make(chan input.Kind, 10)
	control := func(_ context.Context, kind input.Kind) error { music <- kind; return nil }
	w, g := newWolf(t, map[string]string{"slow": ""})
	w.eventRun = startCatalog(t, catalogContext{control: control, opening: g.wolfWaits()}, g.wolfApps, nil)
	w.wait("Looking for your apps")
	w.actions <- input.Action{Kind: input.Stop}
	w.left(false)

	w, g = newWolf(t, unpaired())
	w.eventRun = startCatalog(t, catalogContext{control: control}, g.wolfApps, nil)
	w.wait("Pair this TV with Wolf")
	w.put("slow", "")
	w.ok()
	waitFor(t, "the PIN", func() bool { return w.count("pair") == 1 })
	w.actions <- input.Action{Kind: input.Back}
	waitFor(t, "the check", func() bool { return w.titled("Checking with Wolf") })
	w.actions <- input.Action{Kind: input.Stop}
	w.left(false)
	if len(music) > 0 {
		t.Error("stopped the music")
	}
}

// Stop and the list can be there at the same moment, and the loop takes either.
func TestStopNextToTheListOfApps(t *testing.T) {
	for range 8 {
		music := make(chan input.Kind, 10)
		control := func(_ context.Context, kind input.Kind) error { music <- kind; return nil }
		answer, held, open := make(chan struct{}), make(chan struct{}), make(chan struct{})
		var armed atomic.Bool
		_, g := newWolf(t, nil)
		r := startCatalog(t, catalogContext{control: control, opening: g.wolfWaits()}, func(ctx context.Context) (catalogPage, error) {
			<-answer
			return g.wolfApps(ctx)
		}, func(*image.RGBA) {
			if armed.CompareAndSwap(true, false) {
				close(held)
				<-open
			}
		})
		r.rest()
		armed.Store(true)
		r.actions <- input.Action{Kind: input.Down, At: time.Now()}
		select {
		case <-held:
		case <-time.After(5 * time.Second):
			t.Fatal("no picture while it waits")
		}
		close(answer)
		time.Sleep(150 * time.Millisecond) // the list is there
		r.actions <- input.Action{Kind: input.Stop, At: time.Now()}
		time.Sleep(5 * time.Millisecond)
		close(open)
		time.Sleep(200 * time.Millisecond)
		if len(music) > 0 {
			t.Fatal("stopped the music")
		}
	}
}

const moonlightLogs = "00:00:00 - SDL Info (0): Compiled with SDL 2.32.4\n"

// Before the first picture there is nothing to lose, so Back ends it. After
// that Back can be a key of the game.
func TestBackBeforeTheFirstPicture(t *testing.T) {
	r, g := newWolf(t, map[string]string{"stays": "", "streamlog": moonlightLogs})
	r = startPages(t, r, nil, g.wolfApps)
	r.wait("Desktop")
	r.ok()
	waitFor(t, "the stream", func() bool { return r.count("stream") == 1 })
	time.Sleep(100 * time.Millisecond)
	r.actions <- input.Action{Kind: input.Back}
	r.wait("Desktop")
	r.tap(input.Right)
	r.wait("Steam") // the page has its keys back

	r.put("streamlog", moonlightLogs+"00:00:03 - SDL Info (0): Received first video packet after 100 ms\n")
	r.ok()
	waitFor(t, "the stream", func() bool { return r.count("stream") == 2 })
	time.Sleep(300 * time.Millisecond)
	r.actions <- input.Action{Kind: input.Back}
	time.Sleep(300 * time.Millisecond)
	r.tap(input.Right)
	if r.titled("Firefox") {
		t.Error("Back ended a running app")
	}
	r.actions <- input.Action{Kind: input.Home}
	r.wait("Steam")
	r.finishAll()
}

// Only Wolf can say that the TV is not paired.
func TestPairingThatCannotBeChecked(t *testing.T) {
	r := startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("slow", "")
	r.ok()
	waitFor(t, "the PIN", func() bool { return r.count("pair") == 1 })
	r.drop("slow")
	r.drop("fails")
	r.put("code", "7") // the network drops
	r.actions <- input.Action{Kind: input.Back}
	r.wait("This TV could not")
	if r.says("You stopped the pairing. This TV is not paired yet.") {
		t.Error("says what it cannot know")
	}
	r.put("code", "0")
	r.ok() // Check again
	r.wait("This TV is paired")
	if r.count("pair") != 1 {
		t.Error("asked for another PIN")
	}
	r.finishAll()
}

// A name can fill the whole list. It must not hold up the drawing.
func TestEndlessAppName(t *testing.T) {
	name := strings.Repeat("W", 60000)
	r := startWolf(t, map[string]string{"apps": "Steam\n" + name + "\n"})
	began := time.Now()
	r.wait("Steam")
	r.tap(input.Right)
	r.rest()
	if took := time.Since(began); took > 5*time.Second {
		t.Error("the page took", took)
	}
	r.ok()
	waitFor(t, "a stream with the whole name", func() bool { return strings.HasSuffix(r.asked()[len(r.asked())-1], " "+name) })
	r.rest()
	r.tap(input.Left)
	r.wait("Steam")
	r.finishAll()
}

// The answer to a start can come after the app was told to end. The wait covers
// that and the cancel, and has a limit.
func TestTheEndWaitsForAReservation(t *testing.T) {
	f := testLive()
	f.gate, f.released = make(chan struct{}), make(chan string, 1)
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	r := startCatalog(t, catalogContext{}, onePage(g, nil), nil)
	r.startCard(inGame)
	r.ok()
	assertReceived(t, f.calls, "launch g auto ")
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
	began := time.Now()
	g.settle(200 * time.Millisecond)
	if took := time.Since(began); took < 200*time.Millisecond || took > 2*time.Second {
		t.Error("gave up after", took)
	}
	time.AfterFunc(300*time.Millisecond, func() { close(f.gate) })
	g.settle(quitLimit)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open != 0 {
		t.Error("left a reservation behind")
	}
}
