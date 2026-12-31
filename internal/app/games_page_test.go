package app

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// heldExtras gives no list before the test opens its gate.
type heldExtras struct {
	extrasFixture
	open chan struct{}
	art  chan struct{} // Cover waits for it
}

func holdExtras(f extrasFixture) heldExtras {
	return heldExtras{f, make(chan struct{}), make(chan struct{})}
}

func (f heldExtras) hold(ctx context.Context) error {
	select {
	case <-f.open:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f heldExtras) Checkpoints(ctx context.Context, game string, save games.Save) ([]games.Checkpoint, error) {
	list, err := f.extrasFixture.Checkpoints(ctx, game, save)
	return list, errors.Join(f.hold(ctx), err)
}

func (f heldExtras) Events(ctx context.Context, game string) (games.EventList, error) {
	list, err := f.extrasFixture.Events(ctx, game)
	return list, errors.Join(f.hold(ctx), err)
}

func (f heldExtras) SaveBackups(ctx context.Context, game string) ([]games.SaveBackup, error) {
	list, err := f.extrasFixture.SaveBackups(ctx, game)
	return list, errors.Join(f.hold(ctx), err)
}

func (f heldExtras) Cover(context.Context, string) (io.ReadCloser, error) {
	<-f.art
	return io.NopCloser(strings.NewReader(string(plainCover(color.RGBA{R: 200, G: 30, B: 30, A: 255})))), nil
}

func fullExtras() extrasFixture {
	f := testExtras()
	f.checkpoints = []games.Checkpoint{{ID: "a", Kind: "auto", Created: testNow, Compatible: true}, {ID: "b", Kind: "manual", Name: "Harbor", Created: testNow, Compatible: true}}
	f.events = []games.Event{{ID: "e", Title: "Ticket"}}
	f.backups = []games.SaveBackup{{ID: "b1", Created: testNow, Reason: "event"}, {ID: "b2", Created: testNow, Reason: "restore"}}
	return f
}

type visitOptions struct {
	animated, still, recent bool
	cover                   bool
	settings                func(context.Context) (bool, error)
	games                   *gamesScreen // used by several runs
	wrap                    func(*eventDisplay) display.Display
}

// startVisit runs the catalogue on a list with one game, and opens nothing.
func startVisit(t *testing.T, catalog games.Catalog, f extrasFixture, options visitOptions) eventRun {
	t.Helper()
	g := testGames(t, f)
	g.catalog, g.limit = catalog, 10*time.Second
	if options.games != nil {
		g = *options.games
	}
	screen := &eventDisplay{catalogPaintDisplay: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 200)}}
	r := eventRun{shown: screen, clock: new(atomic.Int64), home: make(chan bool, 1), extrasRun: extrasRun{t: t,
		screen: screen.catalogPaintDisplay, actions: make(chan input.Action, 100), done: make(chan error, 1), calls: f.calls}}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	var forget func(context.Context) error
	if options.recent {
		forget = func(context.Context) error { f.calls <- "remove"; return nil }
	}
	entry := command("Emerald", func(context.Context, <-chan input.Action) error {
		return g.choose(games.Game{ID: "g", SystemID: "gba", Title: "Emerald", HasCover: options.cover}, games.MainSave, nil, forget)
	})
	entry.keepPage = true
	var output display.Display = screen
	if options.wrap != nil {
		output = options.wrap(screen)
	}
	go func() {
		home, err := (catalogContext{display: output, frame: image.NewRGBA(display.Bounds()), actions: r.actions, settings: options.settings,
			musicBackdrop: func() bool { return options.animated }, allowBackdropMotion: func() bool { return !options.still },
			now: func() time.Time { return testNow.Add(time.Duration(r.clock.Load())) },
		}).run(ctx, "Games", func(context.Context) (catalogPage, error) {
			return catalogPage{title: "Games", entries: []catalogEntry{entry}}, nil
		})
		r.home <- home
		r.done <- err
	}()
	r.screen.waitForPage(t)
	return r
}

func (r eventRun) ok() { r.actions <- input.Action{Kind: input.OK, At: time.Now()} }

// The page shows at once and Start waits for nothing.
func TestStartWaitsForNoAnswer(t *testing.T) {
	f := fullExtras()
	r := startVisit(t, holdExtras(f), f, visitOptions{})
	r.ok()
	r.frame()
	r.expect("checkpoints")
	r.ok()
	r.expect("launch g auto ")
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// An OK that was pressed before the page was on screen starts no game.
func TestEarlyOKStartsNothing(t *testing.T) {
	f := fullExtras()
	held := holdExtras(f)
	r := startVisit(t, held, f, visitOptions{})
	r.beforePage(r.ok) // while the page is on its way to the screen
	r.ok()
	r.frame()
	r.expect("checkpoints")
	r.quiet()
	close(held.open)
	r.frame()
	r.quiet()
	r.ok()
	r.expect("launch g auto ", "checkpoints")
}

// The same OK stays good when the answer comes in just before it is handled.
func TestOKWhileTheAnswerAppears(t *testing.T) {
	f := fullExtras()
	held := holdExtras(f)
	r := startVisit(t, held, f, visitOptions{})
	r.ok()
	r.frame()
	r.expect("checkpoints")
	r.beforePage(r.ok)
	close(held.open)
	r.expect("launch g auto ", "checkpoints")
}

// The answer adds cards and leaves the focus alone.
func TestTheAnswerKeepsTheFocus(t *testing.T) {
	f := fullExtras()
	held := holdExtras(f)
	r := startVisit(t, held, f, visitOptions{recent: true})
	r.ok()
	r.frame()
	r.expect("checkpoints")
	start := image.Rect(theme.Left, theme.GamePageCards, theme.Left+theme.GamePageRow, theme.GamePageCards+theme.GamePageRow/2)
	before := r.screen.Snapshot(start)
	close(held.open)
	r.frame()
	if after := r.screen.Snapshot(start); !slices.Equal(before.Pix, after.Pix) {
		t.Error("Start moved or lost the focus")
	}
	r.quiet() // Recently played never starts by itself
	r.ok()
	r.expect("launch g auto ", "checkpoints")
}

// A page with only Start waits as well.
func TestNoGameStartsByItself(t *testing.T) {
	f := testExtras()
	held := holdExtras(f)
	r := startVisit(t, held, f, visitOptions{})
	r.ok()
	r.frame()
	r.expect("checkpoints")
	close(held.open)
	r.frame()
	r.quiet()
	r.ok()
	r.expect("launch g auto ")
}

// Back works at every moment and leaves nothing behind.
func TestBackAtEveryMoment(t *testing.T) {
	for name, steps := range map[string]func(r eventRun, held heldExtras) (pages int){
		"looking": func(eventRun, heldExtras) int { return 1 },
		"cards": func(r eventRun, held heldExtras) int {
			close(held.open)
			r.frame()
			return 1
		},
		"checkpoints": func(r eventRun, held heldExtras) int {
			close(held.open)
			r.frame()
			r.tap(input.Right)
			r.ok()
			r.expect("checkpoints")
			return 2
		},
		"question": func(r eventRun, held heldExtras) int {
			close(held.open)
			r.frame()
			r.tap(input.Down, input.Right, input.Right)
			r.ok()
			r.frame()
			return 2
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := fullExtras()
			held := holdExtras(f)
			r := startVisit(t, held, f, visitOptions{recent: true})
			r.ok()
			r.frame()
			r.expect("checkpoints")
			for range steps(r, held) {
				r.actions <- input.Action{Kind: input.Back}
			}
			r.actions <- input.Action{Kind: input.Back} // out of the list of games
			r.left(false)
			for len(r.calls) > 0 {
				if call := <-r.calls; call != "checkpoints" {
					t.Error("sent", call)
				}
			}
		})
	}
}

// Cancel has the focus in both questions, so a second OK changes nothing.
func TestQuestionsStartOnCancel(t *testing.T) {
	for name, keys := range map[string][]input.Kind{"remove": {input.Down, input.Right, input.Right}, "restore": {input.Down}} {
		t.Run(name, func(t *testing.T) {
			f := fullExtras()
			if name == "restore" {
				f.events = nil // Save backups takes its place
			}
			r := startVisit(t, f, f, visitOptions{recent: true})
			r.page(input.OK)
			r.expect("checkpoints")
			if name == "remove" {
				r.tap(keys...)
			} else {
				r.tap(input.Right, input.Right)
				r.page(input.OK)
			}
			r.ok()
			r.frame()
			confirmable()
			r.ok()
			r.frame()
			for len(r.calls) > 0 {
				if call := <-r.calls; call != "checkpoints" {
					t.Error("sent", call)
				}
			}
			r.quiet()
		})
	}
}

func TestGamePageMotion(t *testing.T) {
	for name, options := range map[string]visitOptions{"moves": {animated: true}, "dark screen": {animated: true, still: true}, "off": {}} {
		t.Run(name, func(t *testing.T) {
			skipFullMinute()
			options.recent = true
			f := fullExtras()
			r := startVisit(t, f, f, options)
			r.page(input.OK)
			r.expect("checkpoints")
			run := func() int32 {
				start := r.shown.parts.Load()
				for range 30 {
					r.clock.Add(int64(theme.EventFrame))
					time.Sleep(10 * time.Millisecond)
				}
				return r.shown.parts.Load() - start
			}
			if frames := run(); frames > 0 != (options.animated && !options.still) || len(r.screen.fullFrames) > 0 {
				t.Errorf("%d frames, %d pages", frames, len(r.screen.fullFrames))
			}
			r.tap(input.Down, input.Right, input.Right)
			r.ok()
			r.frame()
			time.Sleep(50 * time.Millisecond)
			if frames := run(); frames > 0 {
				t.Errorf("%d frames behind a question", frames)
			}
		})
	}
}

// Box art of a game that was left must not reach the next page.
func TestLateArtStaysWithItsVisit(t *testing.T) {
	f := fullExtras()
	held := holdExtras(f)
	close(held.open)
	r := startVisit(t, held, f, visitOptions{recent: true, cover: true})
	r.page(input.OK)
	r.expect("checkpoints")
	r.press(input.Action{Kind: input.Back})
	close(held.art)
	r.still()
	r.page(input.OK)
	r.expect("checkpoints")
	spot := image.Rect(theme.Right-20, theme.GamePageCards-160, theme.Right-19, theme.GamePageCards-159)
	waitFor(t, "the box art", func() bool {
		at := r.screen.Snapshot(spot).RGBAAt(spot.Min.X, spot.Min.Y)
		return at.R > 150 && at.G < 60
	})
}

// The page opens with the scene of the start page, in the same place, without
// another one in between.
func TestGamePageTakesTheSceneAlong(t *testing.T) {
	for _, animated := range []bool{false, true} {
		f := testShelf(2)
		for i := range *f.list {
			(*f.list)[i].HasCover = true
		}
		f.covers = func(string) ([]byte, error) { return plainCover(color.RGBA{R: 200, G: 40, B: 30, A: 255}), nil }
		r := startShelf(t, f, shelfOptions{animated: animated})
		free := image.Rect(theme.GameTextEnd*theme.EventScale, theme.EventMetaY, theme.Right-theme.GameTileSize-40, theme.GameHeroBottom-40)
		tinted := func(shown *image.RGBA) bool {
			sky, last := shown.RGBAAt(free.Min.X+300, free.Min.Y+20), shown.RGBAAt(free.Max.X-8, free.Max.Y-8)
			return sky.R > sky.B && last.R > last.B
		}
		var before *image.RGBA
		waitFor(t, "a scene that rests in the colours of the art", func() bool {
			last := before
			if before == nil || !tinted(before) {
				r.clock.Add(int64(700 * time.Millisecond)) // the colours wait for the focus to rest
			}
			time.Sleep(150 * time.Millisecond)
			before = r.screen.Snapshot(free)
			return last != nil && tinted(before) && slices.Equal(last.Pix, before.Pix)
		})
		for range 40 { // far enough that a scene from its start looks different
			r.clock.Add(int64(theme.EventFrame))
			time.Sleep(8 * time.Millisecond)
		}
		r.rest()
		same := 0
		waitFor(t, "the last frame", func() bool {
			last := r.screen.Snapshot(free)
			time.Sleep(100 * time.Millisecond)
			if before = r.screen.Snapshot(free); !slices.Equal(last.Pix, before.Pix) {
				same = -1
			}
			same++
			return same == 4 // a busy Mac draws slowly
		})
		r.tap() // forgets the frames so far
		var opened *image.RGBA
		r.afterPage(func() { opened = r.screen.Snapshot(free) })
		r.page(input.OK)
		r.expect("open r0")
		if opened == nil || !slices.Equal(before.Pix, opened.Pix) {
			t.Errorf("animated %v: the first frame of the page has another scene", animated)
		}
		if after := r.screen.Snapshot(free); !slices.Equal(before.Pix, after.Pix) {
			t.Errorf("animated %v: the scene changed when the answer came", animated)
		}
	}
}

// lossyPoints forgets the checkpoints of the main save on demand.
type lossyPoints struct {
	extrasFixture
	lost *atomic.Bool
}

func (f lossyPoints) Checkpoints(ctx context.Context, game string, save games.Save) ([]games.Checkpoint, error) {
	list, err := f.extrasFixture.Checkpoints(ctx, game, save)
	if f.lost.Load() {
		return nil, games.ErrHostOffline
	}
	return list, err
}

func (f lossyPoints) SaveBackups(ctx context.Context, game string) ([]games.SaveBackup, error) {
	if f.lost.Load() {
		return nil, nil
	}
	return f.extrasFixture.SaveBackups(ctx, game)
}

func (r eventRun) sendAt(at time.Time, kinds ...input.Kind) {
	for _, kind := range kinds {
		r.actions <- input.Action{Kind: kind, At: at}
	}
}

// Right and OK meant the checkpoints, whose place the event save then took.
func TestKeysFromBeforeNewCardsDoNothing(t *testing.T) {
	f := fullExtras()
	f.eventSave = true
	lossy := lossyPoints{f, new(atomic.Bool)}
	r := startVisit(t, lossy, f, visitOptions{})
	r.page(input.OK)
	r.expect("checkpoints")
	lossy.lost.Store(true)
	pressed := make(chan time.Time, 1)
	// The game, the old cards, and then the others. The keys come while those are
	// on their way to the screen.
	r.beforePage(func() {
		r.beforePage(func() {
			at := time.Now()
			r.sendAt(at, input.Right, input.OK)
			pressed <- at
		})
	})
	r.page(input.OK)
	r.expect("launch g auto ", "checkpoints")
	r.quiet()
	r.sendAt(<-pressed, input.Right, input.Down)
	r.ok() // Start still has the focus
	r.expect("launch g auto ", "checkpoints")
}

// The arrow was pressed, or held, before the question could be read.
func TestEarlyArrowStaysOnCancel(t *testing.T) {
	f := fullExtras()
	r := startVisit(t, f, f, visitOptions{recent: true})
	r.page(input.OK)
	r.expect("checkpoints")
	r.tap(input.Down, input.Right, input.Right)
	pressed := time.Now()
	r.ok()
	r.frame()
	r.sendAt(pressed, input.Right)
	r.actions <- input.Action{Kind: input.Right, Repeat: true}
	confirmable()
	r.ok() // Cancel
	r.screen.waitForPage(t)
	r.expect("checkpoints")
	r.quiet()
	r.ok()
	r.frame()
	r.tap(input.Right)
	confirmable()
	r.ok()
	r.expect("remove")
}

// The lists can be empty when they load again.
func TestArrowsInAnEmptyList(t *testing.T) {
	for name, keys := range map[string][]input.Kind{"checkpoints": {input.Right}, "backups": {input.Down}} {
		t.Run(name, func(t *testing.T) {
			f := fullExtras()
			f.events = nil
			f.eventSave = true
			lossy := lossyPoints{f, new(atomic.Bool)}
			r := startVisit(t, noPoints{lossy}, f, visitOptions{})
			r.page(input.OK)
			r.expect("checkpoints")
			r.tap(keys...)
			lossy.lost.Store(true)
			r.page(input.OK)
			r.tap(input.Down, input.OK, input.Up, input.Right, input.Left, input.Down, input.Down, input.OK)
			r.turn(input.Back)
			r.finishAll()
		})
	}
}

// noPoints answers with an empty list where lossyPoints fails.
type noPoints struct{ lossyPoints }

func (f noPoints) Checkpoints(ctx context.Context, game string, save games.Save) ([]games.Checkpoint, error) {
	list, _ := f.lossyPoints.Checkpoints(ctx, game, save)
	return list, nil
}

func (r eventRun) finishAll() {
	r.t.Helper()
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

func TestCheckpointClearsTheErrorOfStart(t *testing.T) {
	f := fullExtras()
	f.busy = new(atomic.Bool)
	r := startVisit(t, f, f, visitOptions{})
	r.page(input.OK)
	r.expect("checkpoints")
	text := image.Rect(theme.Left, theme.EventMetaY, theme.Left+theme.EventTextWidth, theme.GamePageCards)
	plain := r.screen.Snapshot(text)
	f.busy.Store(true)
	r.page(input.OK)
	r.expect("launch g auto ", "checkpoints")
	if slices.Equal(r.screen.Snapshot(text).Pix, plain.Pix) {
		t.Fatal("no error")
	}
	f.busy.Store(false)
	r.tap(input.Right)
	r.page(input.OK)
	r.expect("checkpoints")
	r.page(input.OK)
	r.expect("launch g auto a", "checkpoints")
	r.page(input.Back)
	r.expect("checkpoints")
	if !slices.Equal(r.screen.Snapshot(text).Pix, plain.Pix) {
		t.Error("the old error came back")
	}
}

// The page says that the game starts before the service answers. A second OK
// asks for nothing, and Back still cancels.
func TestStartingShowsAtOnce(t *testing.T) {
	for name, back := range map[string]bool{"starts": false, "back": true} {
		for card, keys := range map[string][]input.Kind{"main": nil, "checkpoint": {input.Right}} {
			t.Run(name+" "+card, func(t *testing.T) {
				f := fullExtras()
				f.gate, f.released = make(chan struct{}), make(chan string, 10)
				r := startVisit(t, f, f, visitOptions{})
				r.page(input.OK)
				r.expect("checkpoints")
				launch, area := "launch g auto ", image.Rect(theme.Left, theme.GamePageCards, theme.Left+theme.EventCardWidth, theme.GamePageCards+theme.EventCardHeight)
				if keys != nil {
					r.tap(keys...)
					r.page(input.OK)
					r.expect("checkpoints")
					launch, area = "launch g auto a", image.Rect(theme.Left, theme.GameListTop, theme.Left+theme.EventTextWidth, theme.GameListTop+theme.GameListRowHeight)
				}
				rest := r.screen.Snapshot(area)
				r.ok()
				r.expect(launch)
				// The request runs beside the page.
				waitFor(t, "the word that the game starts", func() bool { return !slices.Equal(r.screen.Snapshot(area).Pix, rest.Pix) })
				r.ok()
				r.quiet()
				if back {
					r.actions <- input.Action{Kind: input.Back}
					r.screen.waitForPage(t)
				}
				close(f.gate)
				if !back {
					r.screen.waitForPage(t)
				}
				r.expect("checkpoints")
				r.quiet()
				if !slices.Equal(r.screen.Snapshot(area).Pix, rest.Pix) {
					t.Error("it still says so")
				}
			})
		}
	}
}

// From a list and from the matches the page opens in the colours of the art, and
// Back shows the same picture as before.
func TestListAndSearchHandOver(t *testing.T) {
	for name, search := range map[string]bool{"list": false, "search": true} {
		t.Run(name, func(t *testing.T) {
			f := testList(30, 100)
			var r eventRun
			if search {
				r = startSearch(t, f)
				r.write("harbor")
				f.requested(t, "harbor/")
				r.tap()
				r.actions <- input.Action{Kind: input.Right}
				r.frame()
				r.tap(input.Right, input.Right, input.Right)
			} else {
				r = startConsole(t, f, shelfOptions{})
				r.tap(input.Down, input.Down, input.Down, input.Right)
			}
			all := display.Bounds()
			all.Max.X, all.Min.Y = theme.Width, theme.EventMetaY // the clock can move on
			var before *image.RGBA
			waitFor(t, "a page that rests", func() bool {
				r.clock.Add(int64(time.Second))
				last := r.screen.Snapshot(all)
				time.Sleep(150 * time.Millisecond)
				before = r.screen.Snapshot(all)
				return slices.Equal(last.Pix, before.Pix)
			})
			free := image.Rect(theme.GameTextEnd*theme.EventScale, theme.EventMetaY, theme.Right, theme.GamePageCards)
			r.tap()
			var opened *image.RGBA
			r.afterPage(func() { opened = r.screen.Snapshot(free) })
			r.page(input.OK)
			<-r.calls
			if after := r.screen.Snapshot(free); opened == nil || !slices.Equal(after.Pix, opened.Pix) {
				t.Error("the first frame has another scene or no box art")
			}
			r.press(input.Action{Kind: input.Back})
			if after := r.screen.Snapshot(all); !slices.Equal(after.Pix, before.Pix) {
				t.Error("Back leads to another picture")
			}
		})
	}
}

// The display can go on working after a page is on screen. A key from that
// moment was meant for the page.
func TestKeyBeforePresentReturns(t *testing.T) {
	f := fullExtras()
	r := startVisit(t, holdExtras(f), f, visitOptions{})
	r.afterPage(func() { r.ok(); time.Sleep(50 * time.Millisecond) })
	r.ok()
	r.expect("checkpoints", "launch g auto ")
}

// The rows show before the service answers. When they stay, so do the keys that
// were meant for them.
func TestSameRowsKeepTheirKeys(t *testing.T) {
	f := fullExtras()
	r := startVisit(t, f, f, visitOptions{})
	r.page(input.OK)
	r.expect("checkpoints")
	r.tap(input.Right)
	r.beforePage(func() {
		r.beforePage(func() { r.sendAt(time.Now(), input.Down, input.OK) })
	})
	r.actions <- input.Action{Kind: input.OK}
	r.expect("checkpoints", "launch g auto b")
}

// New cards change nothing in the header.
func TestNewCardsLeaveTheHeaderAlone(t *testing.T) {
	f := fullExtras()
	held := holdExtras(f)
	r := startVisit(t, held, f, visitOptions{settings: func(context.Context) (bool, error) { return false, errors.New("opened the settings") }})
	r.ok()
	r.frame()
	r.expect("checkpoints")
	r.tap(input.Up)
	pressed := time.Now()
	close(held.open)
	r.frame()
	r.sendAt(pressed, input.Right, input.OK)
	r.left(true)
}

// The page is back at once after a game. The next start waits until the service
// has let go of the last one.
func TestNextStartFollowsTheLast(t *testing.T) {
	f := fullExtras()
	f.released = make(chan string) // Cancel waits for the test
	r := startVisit(t, f, f, visitOptions{})
	r.page(input.OK)
	r.expect("checkpoints")
	began := time.Now()
	r.page(input.OK)
	r.expect("launch g auto ", "checkpoints")
	if took := time.Since(began); took > releaseLimit/2 {
		t.Error("the page came back after", took)
	}
	r.ok()
	r.quiet() // it says Starting
	r.page(input.Back)
	r.expect("checkpoints")
	r.ok()
	r.quiet()
	assertReceived(t, f.released, "prepared")
	r.expect("launch g auto ", "checkpoints")
	assertReceived(t, f.released, "prepared")
	r.quiet() // the start that Back ended reserved nothing
	select {
	case id := <-f.released:
		t.Error("cancelled again:", id)
	default:
	}
}

// An abandoned start can still get its answer. Another waits for the end of it.
func TestStartAfterAnAbandonedOne(t *testing.T) {
	f := fullExtras()
	f.gate, f.released = make(chan struct{}), make(chan string)
	r := startVisit(t, f, f, visitOptions{})
	r.page(input.OK)
	r.expect("checkpoints")
	r.ok()
	r.expect("launch g auto ")
	r.page(input.Back)
	r.expect("checkpoints")
	r.ok()
	r.quiet()
	close(f.gate)
	r.quiet()
	assertReceived(t, f.released, "prepared")
	r.expect("launch g auto ", "checkpoints")
	assertReceived(t, f.released, "prepared")
}

// Iglo Home ends only when the service has let go of the last game, or does not
// answer.
func TestQuitWaitsForTheCancel(t *testing.T) {
	f := fullExtras()
	f.released = make(chan string)
	g := testGames(t, f)
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 1000)}
	list := listedCatalog{f}
	actions, done := make(chan input.Action, 20), make(chan error, 1)
	ctx, quit := context.WithCancel(t.Context())
	defer quit()
	go func() { done <- Run(ctx, screen, actions, Options{Games: g.client, GameCatalog: list}) }()
	actions <- input.Action{Kind: input.Right}
	actions <- input.Action{Kind: input.Right}
	started := false
	for range 40 { // through the dashboard, the consoles and the list
		select {
		case call := <-f.calls:
			if started = strings.HasPrefix(call, "launch"); !started {
				actions <- input.Action{Kind: input.OK}
			}
		case <-time.After(300 * time.Millisecond):
			actions <- input.Action{Kind: input.OK}
		}
		if started {
			break
		}
	}
	if !started {
		t.Fatal("no game started")
	}
	time.Sleep(200 * time.Millisecond) // the session ends at once
	quit()
	select {
	case <-done:
		t.Fatal("left the reservation behind")
	case <-time.After(200 * time.Millisecond):
	}
	assertReceived(t, f.released, "prepared")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("still running")
	}
}

type listedCatalog struct{ extrasFixture }

func (f listedCatalog) Recent(context.Context) ([]games.Game, error) {
	return []games.Game{{ID: "g", SystemID: "gba", Title: "Emerald", Save: games.MainSave}}, nil
}

func (listedCatalog) RemoveRecent(context.Context, string, games.Save) error { return nil }
