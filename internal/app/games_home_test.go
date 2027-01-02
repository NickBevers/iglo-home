package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// shelfFixture has consoles and recent games that a test can change and hold.
type shelfFixture struct {
	historyFixture
	down   *atomic.Bool
	gate   chan struct{} // Recent waits for it, when set
	labels chan struct{} // Systems waits for it, when set
	covers func(id string) ([]byte, error)
}

func testShelf(count int) shelfFixture {
	var list []games.Game
	for i := range count {
		list = append(list, games.Game{ID: fmt.Sprint("r", i), SystemID: "gba", Title: fmt.Sprint("Game ", i)})
	}
	return shelfFixture{historyFixture: testHistory(list...), down: new(atomic.Bool)}
}

func (f shelfFixture) Systems(context.Context) ([]games.System, error) {
	if f.labels != nil {
		<-f.labels
	}
	if f.down.Load() {
		return nil, errors.New("Cannot reach the games service")
	}
	return []games.System{{ID: "gb", Label: "Game Boy", Count: 1}, {ID: "gba", Label: "Game Boy Advance", Count: 2}, {ID: "nds", Label: "Nintendo DS"}, {ID: "snes", Label: "SNES"}}, nil
}

func (f shelfFixture) Recent(ctx context.Context) ([]games.Game, error) {
	if f.gate != nil {
		<-f.gate
	}
	return append([]games.Game(nil), *f.list...), nil
}

func (f shelfFixture) Checkpoints(_ context.Context, id string, save games.Save) ([]games.Checkpoint, error) {
	if save != games.MainSave {
		id += " " + string(save)
	}
	f.calls <- "open " + id
	return nil, nil
}

func (f shelfFixture) Games(_ context.Context, system, _, _ string) (games.Page, error) {
	f.calls <- "list " + system
	return games.Page{Games: []games.Game{{ID: "first", SystemID: system, Title: "First"}}}, nil
}

func (f shelfFixture) Cover(_ context.Context, id string) (io.ReadCloser, error) {
	data, err := f.covers(id)
	return io.NopCloser(bytes.NewReader(data)), err
}

func plainCover(ink color.RGBA) []byte {
	art := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(art, art.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, art); err != nil {
		panic(err)
	}
	return data.Bytes()
}

type shelfOptions struct {
	animated, still bool // still holds the movement, as a dark screen does
	settings        func(context.Context) (bool, error)
	first           func(chan input.Action) // runs when the first page is on screen
	root            catalogLoader           // instead of the start page
}

func startShelf(t *testing.T, f shelfFixture, options shelfOptions) eventRun {
	t.Helper()
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	if options.root == nil {
		options.root = g.consoles
	}
	screen := &eventDisplay{catalogPaintDisplay: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 200)}}
	r := eventRun{shown: screen, clock: new(atomic.Int64), home: make(chan bool, 1), extrasRun: extrasRun{t: t,
		screen: screen.catalogPaintDisplay, actions: make(chan input.Action, 100), done: make(chan error, 1), calls: f.calls}}
	if options.first != nil {
		// The first frame only says that the page loads.
		r.afterPage(func() { r.afterPage(func() { options.first(r.actions) }) })
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	go func() {
		home, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions, settings: options.settings,
			musicBackdrop: func() bool { return options.animated }, allowBackdropMotion: func() bool { return !options.still },
			now: func() time.Time { return testNow.Add(time.Duration(r.clock.Load())) },
		}).run(ctx, "Games", options.root)
		r.home <- home
		r.done <- err
	}()
	r.screen.waitForPage(t)
	return r
}

func (r eventRun) tap(kinds ...input.Kind) {
	r.t.Helper()
	for _, kind := range kinds {
		r.actions <- input.Action{Kind: kind}
	}
	waitFor(r.t, "the keys", func() bool { return len(r.actions) == 0 })
	time.Sleep(20 * time.Millisecond) // the last one may still draw
	for len(r.screen.fullFrames) > 0 {
		<-r.screen.fullFrames
	}
}

// opened presses OK, names what opens and returns.
func (r eventRun) opened(call string) {
	r.t.Helper()
	r.page(input.OK)
	r.expect(call)
	r.back(1)
	r.frame() // the page loads again
	r.rest()  // an OK from before that would mean another tile
}

func TestStartPageKeepsBothPlaces(t *testing.T) {
	f := testShelf(9)
	r := startShelf(t, f, shelfOptions{})
	r.opened("open r0")
	r.tap(input.Right, input.Right)
	r.opened("open r2")
	r.tap(input.Down, input.Right)
	r.opened("list gba")
	r.tap(input.Up)
	// The game that was played is in front now, and keeps the focus.
	list := *f.list
	r.page(input.OK)
	r.expect("open r2")
	*f.list = append([]games.Game{list[2], list[0], list[1]}, list[3:]...)
	r.back(1)
	r.frame()
	r.rest()
	r.opened("open r2")
	r.tap(input.Right)
	r.opened("open r0")
	r.tap(input.Down)
	r.opened("list gba")
	r.finish()
}

func TestStartPageHeldArrow(t *testing.T) {
	for name, held := range map[string]input.Action{"keyboard": {Repeat: true}, "TV remote": {Repeat: true, PossibleTap: true}} {
		t.Run(name, func(t *testing.T) {
			f := testShelf(20)
			f.covers = func(string) ([]byte, error) { return plainCover(color.RGBA{R: 200, A: 255}), nil }
			for i := range *f.list {
				(*f.list)[i].HasCover = true
			}
			r := startShelf(t, f, shelfOptions{})
			for _, end := range []struct {
				kind input.Kind
				game string
			}{{input.Right, "r19"}, {input.Left, "r0"}} {
				held.Kind = end.kind
				before := r.shown.parts.Load()
				r.actions <- input.Action{Kind: end.kind}
				for range 60 {
					r.actions <- held
				}
				waitFor(t, "the queue", func() bool { return len(r.actions) == 0 })
				r.quiet()
				// One frame for each of the 19 steps at most, and one for each cover.
				if frames := r.shown.parts.Load() - before; frames > 19+20 {
					t.Errorf("%d frames", frames)
				}
				for len(r.screen.fullFrames) > 0 {
					<-r.screen.fullFrames // the scene that follows
				}
				r.opened("open " + end.game)
			}
			// A held Down or Up stays in its row.
			r.actions <- input.Action{Kind: input.Down, Repeat: true}
			r.opened("open r0")
			r.tap(input.Down)
			r.actions <- input.Action{Kind: input.Up, Repeat: true}
			r.opened("list gb")
			r.finish()
		})
	}
}

// Keys pressed while the page loads again count, and OK does not.
func TestStartPageKeysDuringAReload(t *testing.T) {
	f := testShelf(5)
	f.labels = make(chan struct{}, 10)
	f.labels <- struct{}{}
	r := startShelf(t, f, shelfOptions{})
	r.page(input.OK)
	r.expect("open r0")
	list := *f.list
	*f.list = []games.Game{list[4], list[2], list[1], list[0]}
	r.back(1)
	r.tap(input.Right, input.Right)
	r.actions <- input.Action{Kind: input.OK}
	r.quiet()
	f.labels <- struct{}{}
	r.frame()
	f.labels <- struct{}{}
	r.opened("open r2")
	r.finish()
}

func TestStartPageWithoutAnswer(t *testing.T) {
	f := testShelf(3)
	r := startShelf(t, f, shelfOptions{})
	r.tap(input.Right)
	r.page(input.OK)
	r.expect("open r1")
	f.down.Store(true)
	r.back(1)
	r.frame()
	r.page(input.OK) // Refresh, and still no answer
	f.down.Store(false)
	r.page(input.OK)
	r.opened("open r1")
	r.finish()
}

func TestStartPageHeader(t *testing.T) {
	f := testShelf(2)
	opened := make(chan string, 1)
	r := startShelf(t, f, shelfOptions{settings: func(context.Context) (bool, error) { opened <- "settings"; return false, nil }})
	onSearch := func() bool { return r.screen.focused(searchBox()) }
	r.tap(input.Down, input.Up, input.Up)
	waitFor(t, "Search", onSearch)
	r.tap(input.Right, input.OK)
	assertReceived(t, opened, "settings")
	r.tap(input.Left)
	waitFor(t, "Search from the settings", onSearch)
	r.tap(input.Right, input.Right, input.Left, input.Back)
	if onSearch() {
		t.Error("Back stays in the header")
	}
	r.tap(input.Right)
	r.opened("open r1")
	r.tap(input.Up)
	r.turn(input.OK) // the search, which needs no load
	r.back(1)
	r.frame()
	waitFor(t, "Search after a search", onSearch)
	r.tap(input.Down)
	r.opened("open r1")
	r.tap(input.Up, input.Right, input.Right)
	r.actions <- input.Action{Kind: input.OK}
	r.left(true)
}

func tileSpot(position int) image.Rectangle {
	at := image.Pt(theme.Left+position*theme.GameTilePitch+theme.GameTileSize/2, theme.GameTileTop+theme.GameTileSize/2)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}
}

func (r eventRun) tileInk(position int) color.RGBA {
	spot := tileSpot(position)
	return r.screen.Snapshot(spot).RGBAAt(spot.Min.X, spot.Min.Y)
}

func TestStartPageLateAndMissingArt(t *testing.T) {
	f := testShelf(3)
	red := color.RGBA{R: 200, G: 20, B: 20, A: 255}
	gate, asked := make(chan struct{}), new(atomic.Int32)
	f.covers = func(id string) ([]byte, error) {
		asked.Add(1)
		if id == "r1" {
			return nil, games.ErrCoverMissing
		}
		<-gate
		return plainCover(red), nil
	}
	for i := range *f.list {
		(*f.list)[i].HasCover = true
	}
	r := startShelf(t, f, shelfOptions{})
	if r.tileInk(0) == red {
		t.Fatal("art before it came")
	}
	r.tap(input.Right, input.Left) // the page goes on without art
	close(gate)
	waitFor(t, "the art of the first game", func() bool { return r.tileInk(0) == red })
	waitFor(t, "the art of the last game", func() bool { return r.tileInk(2).R > 100 })
	r.tap(input.Right, input.Right, input.Left)
	if n := asked.Load(); n != 3 || r.tileInk(1).R > 100 {
		t.Errorf("asked for %d covers, tile %v", n, r.tileInk(1))
	}
	r.finish()
}

func TestRecentCoverReachesTheStream(t *testing.T) {
	covers := make(chan bool, 1)
	client, err := games.New(games.Options{Host: "wolf", Executable: "true", StreamHandoff: func(picture display.Picture, _ func() error) error {
		covers <- shows(picture.Frame, color.RGBA{R: 200, G: 20, B: 20, A: 255})
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	f := testShelf(1)
	red := color.RGBA{R: 200, G: 20, B: 20, A: 255}
	(*f.list)[0].HasCover = true
	f.covers = func(string) ([]byte, error) { return plainCover(red), nil }
	g := gamesScreen{client: client, catalog: f}
	r := startList(t, f.calls, g.consoles)
	spot := tileSpot(0)
	waitFor(t, "the art", func() bool { return r.screen.Snapshot(spot).RGBAAt(spot.Min.X, spot.Min.Y) == red })
	r.page(input.OK)
	r.page(input.OK)
	select {
	case cover := <-covers:
		if !cover {
			t.Fatal("the last picture has no artwork")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no stream")
	}
}

func TestStartPageMotion(t *testing.T) {
	for name, options := range map[string]shelfOptions{"moves": {animated: true}, "dark screen": {animated: true, still: true}, "off": {}} {
		t.Run(name, func(t *testing.T) {
			skipFullMinute()
			r := startShelf(t, testShelf(3), options)
			for i := range 30 {
				r.at(time.Duration(i) * theme.EventFrame)
				time.Sleep(10 * time.Millisecond)
			}
			if moves := r.shown.parts.Load() > 0; moves != (options.animated && !options.still) || len(r.screen.fullFrames) > 0 {
				t.Errorf("%d frames, %d pages", r.shown.parts.Load(), len(r.screen.fullFrames))
			}
			r.finish()
		})
	}
}

// skipFullMinute is for tests that count frames. The clock on the page draws one
// of its own at each full minute.
func skipFullMinute() {
	if left := untilNextMinute(time.Now()); left < 5*time.Second {
		time.Sleep(left + 100*time.Millisecond)
	}
}

// With animation off the scene follows in one page and then nothing draws.
func TestStartPageSceneFollowsWithoutAnimation(t *testing.T) {
	skipFullMinute()
	r := startShelf(t, testShelf(0), shelfOptions{})
	r.actions <- input.Action{Kind: input.Right}
	waitFor(t, "the selection", func() bool { return r.shown.parts.Load() == 1 })
	r.still()
	for range 100 {
		r.clock.Add(int64(theme.EventFrame))
		if len(r.screen.fullFrames) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.frame()
	r.at(time.Hour)
	r.still()
	if n := r.shown.parts.Load(); n != 1 {
		t.Errorf("%d frames", n)
	}
	r.finish()
}

// Each new scene begins with one full page, also when a tap comes in the middle
// of a change. The bound leaves room for a slow machine.
func TestStartPageSceneFollowsQuickTaps(t *testing.T) {
	r := startShelf(t, testShelf(0), shelfOptions{animated: true})
	began := time.Now()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
				r.at(time.Since(began))
			}
		}
	}()
	time.Sleep(200 * time.Millisecond) // the neighbours get their stills
	for i, kind := range []input.Kind{input.Right, input.Left, input.Right} {
		for len(r.screen.fullFrames) > 0 {
			<-r.screen.fullFrames
		}
		pressed := time.Now()
		r.actions <- input.Action{Kind: kind}
		select {
		case <-r.screen.fullFrames:
			if took := time.Since(pressed); took > 280*time.Millisecond {
				t.Errorf("tap %d: the scene began after %v", i, took)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("tap %d: no new scene", i)
		}
		time.Sleep(100 * time.Millisecond) // in the middle of the change
	}
	r.finish()
}

// Keys that never stop and select nothing new must not hold up the scene.
func TestStartPageSceneFollowsDuringABacklog(t *testing.T) {
	r := startShelf(t, testShelf(0), shelfOptions{animated: true})
	began, keys := time.Now(), 0
	r.actions <- input.Action{Kind: input.Right}
	for ; time.Since(began) < 5*time.Second && len(r.screen.fullFrames) == 0; keys++ {
		r.at(time.Since(began))
		for len(r.actions) > 5 {
			time.Sleep(100 * time.Microsecond)
		}
		r.actions <- input.Action{Kind: [...]input.Kind{input.Up, input.Down}[keys%2]}
	}
	if took := time.Since(began); took > time.Second {
		t.Errorf("no new scene after %v and %d keys", took, keys)
	}
	if keys%2 == 1 {
		r.actions <- input.Action{Kind: input.Down}
	}
	r.tap()
	r.finish()
}

func TestIdleStartPageNeedsNoMemory(t *testing.T) {
	for name, keys := range map[string][]input.Kind{"recent": nil, "consoles": {input.Down}} {
		t.Run(name, func(t *testing.T) {
			f := testShelf(9)
			g := testGames(t, f.extrasFixture)
			g.catalog = f
			shown := &countingDisplay{full: make(chan struct{}, 10)}
			actions, done := make(chan input.Action, 5), make(chan error, 1)
			go func() {
				_, err := (catalogContext{display: shown, frame: image.NewRGBA(display.Bounds()), actions: actions,
					settings:      func(context.Context) (bool, error) { return false, nil },
					musicBackdrop: func() bool { return true }, allowBackdropMotion: func() bool { return true },
				}).run(t.Context(), "Games", g.consoles)
				done <- err
			}()
			<-shown.full
			<-shown.full
			for _, key := range keys {
				actions <- input.Action{Kind: key}
				<-shown.full
				<-shown.full // the scene of the console
			}
			waitFor(t, "a scene at rest", func() bool { return shown.frames.Load() > 10 })
			before, frames := shown.allocs.Load(), shown.frames.Load()
			waitFor(t, "20 frames", func() bool { return shown.frames.Load() > frames+20 })
			each := float64(shown.allocs.Load()-before) / float64(shown.frames.Load()-frames)
			t.Logf("%.2f allocations per frame", each)
			if each >= 1 {
				t.Errorf("%.1f allocations per frame", each)
			}
			actions <- input.Action{Kind: input.Home}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGameTilesAreBounded(t *testing.T) {
	f := testShelf(60)
	f.covers = func(string) ([]byte, error) { return plainCover(color.RGBA{G: 200, A: 255}), nil }
	for i := range *f.list {
		(*f.list)[i].HasCover = true
	}
	page, err := (gamesScreen{catalog: f}).consoles(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	tiles, route := newGameTiles(), &catalogRoute{page: page}
	for _, index := range []int{1, 30, 60, 1} {
		route.place = page.gameHome.Select(route.place, index)
		for tiles.next(t.Context(), route); tiles.job != 0; tiles.next(t.Context(), route) {
			if !tiles.receive(<-tiles.ready, route) {
				t.Fatal("no art")
			}
			if len(tiles.shown) > theme.GameTiles {
				t.Fatal(len(tiles.shown), "tiles in memory")
			}
		}
		for i := max(0, index-4); i < min(60, index+3); i++ {
			if tiles.cover(page.gameHome.Rows[gamehome.Recent][i].Art) == nil {
				t.Errorf("game %d has no art beside game %d", i, index-1)
			}
		}
	}
}

// afterPage runs once while the next full page is being presented. The loop
// takes no key before it ends.
func (r eventRun) afterPage(then func()) { r.shown.shown.Store(&then) }

// beforePage runs once while the next full page is on its way to the screen.
func (r eventRun) beforePage(then func()) { r.shown.coming.Store(&then) }

// remove takes the selected game from the list. The labels are held, so the old
// tiles stay on screen.
func (r eventRun) remove(calls ...string) {
	r.t.Helper()
	r.page(input.OK)
	r.expect(calls[0])
	r.actions <- input.Action{Kind: input.Right}
	r.actions <- input.Action{Kind: input.OK}
	r.frame()
	r.actions <- input.Action{Kind: input.Right}
	confirmable()
	r.actions <- input.Action{Kind: input.OK}
	r.expect(calls[1])
	r.frame()
	r.frame()
}

func bothSaves() shelfFixture {
	f := testShelf(1)
	event := (*f.list)[0]
	event.Save = games.EventSave
	*f.list = append(*f.list, event)
	f.labels = make(chan struct{}, 10)
	f.labels <- struct{}{}
	return f
}

func TestBackWhileTheOldTilesShow(t *testing.T) {
	f := bothSaves()
	r := startShelf(t, f, shelfOptions{})
	r.remove("open r0", "remove r0 ")
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)
	close(f.labels)
}

// says looks for a notice under the title.
func (r eventRun) says(notice string) bool { return r.saysAt(theme.Left, notice) }

func (r eventRun) saysAt(left int, notice string) bool {
	return r.writtenAt(theme.EventMetaY, theme.GameHeroBottom, left, theme.EventNote, notice)
}

// writtenAt looks for a line with its baseline from top to end.
func (r eventRun) writtenAt(top, end, left int, ink color.RGBA, notice string) bool {
	return r.writtenIn(theme.MinText, top, end, left, ink, notice)
}

func (r eventRun) writtenIn(size, top, end, left int, ink color.RGBA, notice string) bool {
	fonts, err := text.New()
	if err != nil {
		r.t.Fatal(err)
	}
	return written(fonts, size, r.screen.Snapshot(display.Bounds()), top, end, left, ink, notice)
}

// brighter says that want has ink where shown has none.
func brighter(shown, want *image.RGBA, ink color.RGBA) bool {
	for y := want.Rect.Min.Y; y < want.Rect.Max.Y; y++ {
		for x := want.Rect.Min.X; x < want.Rect.Max.X; x++ {
			if want.RGBAAt(x, y) == ink && shown.RGBAAt(x, y).G < ink.G-32 {
				return true
			}
		}
	}
	return false
}

func written(fonts *text.Fonts, size int, screen *image.RGBA, top, end, left int, ink color.RGBA, notice string) bool {
	shown := screen.SubImage(image.Rect(left, 0, left+fonts.Width(size, notice), end)).(*image.RGBA)
	for y := top; y < end; y++ {
		line := image.Rect(shown.Rect.Min.X, y-size, shown.Rect.Max.X, y).Intersect(shown.Rect)
		want := image.NewRGBA(line)
		draw.Draw(want, line, shown, line.Min, draw.Src)
		fonts.Draw(want, image.Pt(left, y), size, ink, notice)
		// Where the text is already, drawing it again changes only its edges.
		if !brighter(shown, want, ink) {
			return true
		}
	}
	return false
}

// The event save takes the place of the main save. An OK for the page before
// must not open it, however late the loop reads the key.
func TestOKWhileTheNewTilesAppear(t *testing.T) {
	f := bothSaves()
	r := startShelf(t, f, shelfOptions{})
	r.remove("open r0", "remove r0 ")
	waitFor(t, "why the page takes no OK", func() bool { return r.says("Loading") })
	r.beforePage(func() { r.actions <- input.Action{Kind: input.OK, At: time.Now()} })
	f.labels <- struct{}{}
	r.frame()
	r.quiet()
	if r.says("Loading") {
		t.Error("the loaded page still says Loading")
	}
	close(f.labels)
	r.actions <- input.Action{Kind: input.OK, At: time.Now()}
	r.expect("open r0 event")
	r.frame()
	r.frame()
	r.back(1)
	r.frame()
	r.finish()
}

func TestSlowHistoryHoldsUpNoConsole(t *testing.T) {
	for name, test := range map[string]struct {
		keys    []input.Kind
		console int
		scene   theme.GameScene
		opens   string
	}{"untouched": {nil, 0, theme.GameWindmill, "list gb"}, "moved": {[]input.Kind{input.Right}, 1, theme.GameWaterfall, "list gba"}} {
		t.Run(name, func(t *testing.T) {
			f := testShelf(3)
			f.gate = make(chan struct{})
			r := startShelf(t, f, shelfOptions{}) // fails after 3 seconds
			if !r.saysAt(theme.Left+theme.EventNoteInset, "Recently played is loading.") {
				t.Error("nothing says that the history is on its way")
			}
			r.tap(test.keys...)
			left := theme.Left + test.console*(theme.EventCardWidth+theme.EventCardGap)
			card := image.Rect(left, theme.EventCardTop, left+theme.EventCardWidth, theme.EventCardTop+theme.EventCardHeight)
			focused := func() bool { return r.screen.edge(card) == color.RGBA(test.scene.Inks[theme.GameAccent]) }
			waitFor(t, "the console", focused)
			close(f.gate)
			r.frame()
			if !focused() {
				t.Error("the history moved the focus")
			}
			r.opened(test.opens)
			r.tap(input.Up)
			r.opened("open r0")
			r.finish()
		})
	}
}

// Up led to Search when the keys were pressed. The history that arrives in
// between must not turn them into the start of a game.
// The history was in time, so slow consoles must not cost the selected game.
func TestSlowConsolesKeepTheGame(t *testing.T) {
	for range 8 { // both answers are ready, and select picks one at random
		t.Run("", func(t *testing.T) {
			t.Parallel()
			f := testShelf(3)
			f.labels = make(chan struct{})
			g := testGames(t, f.extrasFixture)
			g.catalog = f
			time.AfterFunc(theme.GameHistoryWait+100*time.Millisecond, func() { close(f.labels) })
			page, err := g.consoles(t.Context())
			if err != nil || page.later != nil || len(page.gameHome.Rows[gamehome.Recent]) != 3 {
				t.Fatal("the recent games are missing", err)
			}
		})
	}
}

func TestSlowHistoryWaitsForQueuedKeys(t *testing.T) {
	for range 4 {
		f := testShelf(3)
		f.gate = make(chan struct{})
		r := startShelf(t, f, shelfOptions{first: func(actions chan input.Action) {
			close(f.gate)
			time.Sleep(100 * time.Millisecond) // the history is there now
			actions <- input.Action{Kind: input.Up, At: time.Now()}
			actions <- input.Action{Kind: input.OK, At: time.Now()}
		}})
		r.quiet()
		r.back(1) // from the search
		waitFor(t, "Search", func() bool { return r.screen.focused(searchBox()) })
		r.actions <- input.Action{Kind: input.Home}
		r.left(true)
	}
}

func TestOldCoverFailureStaysWithItsPage(t *testing.T) {
	f := testShelf(1)
	(*f.list)[0].HasCover = true
	red := color.RGBA{R: 200, G: 20, B: 20, A: 255}
	asked, late, second := new(atomic.Int32), make(chan struct{}), make(chan struct{})
	f.covers = func(string) ([]byte, error) {
		if asked.Add(1) == 1 {
			<-late
			return nil, errors.New("timeout")
		}
		<-second
		return plainCover(red), nil
	}
	r := startShelf(t, f, shelfOptions{})
	r.opened("open r0")
	close(late)
	time.Sleep(50 * time.Millisecond)
	close(second)
	waitFor(t, "the art", func() bool { return r.tileInk(0) == red })
	r.finish()
}
