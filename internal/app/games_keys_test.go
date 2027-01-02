package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/searchkeys"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// liveGame is a game whose lists change while the test runs.
type liveGame struct {
	extrasFixture
	*liveState
}

type liveState struct {
	mu      sync.Mutex
	points  []games.Checkpoint
	copies  []games.SaveBackup
	err     error         // of the checkpoints
	hold    chan struct{} // the lists wait for it
	starts  error         // of Prepare
	open    int           // reservations
	most    int
	streams chan struct{} // a stream ends with each, or at once without
}

func testLive() liveGame {
	f := liveGame{fullExtras(), &liveState{}}
	f.eventSave = true
	f.eventPoints = []games.Checkpoint{autoPoint(50)}
	f.points, f.copies = []games.Checkpoint{autoPoint(1), manualPoint(2)}, f.backups
	return f
}

// Each checkpoint has a time of its own, which its row shows.
func autoPoint(n int) games.Checkpoint {
	return games.Checkpoint{ID: fmt.Sprint("p", n), Kind: "auto", Created: pointTime(n), Compatible: true}
}

func manualPoint(n int) games.Checkpoint {
	point := autoPoint(n)
	point.Kind = "manual"
	return point
}

func pointTime(n int) time.Time { return testNow.Add(-time.Duration(n) * time.Minute) }

func (f liveGame) set(change func(*liveState)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f.liveState)
}

func (f liveGame) wait(ctx context.Context) error {
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	if hold == nil {
		return nil
	}
	select {
	case <-hold:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f liveGame) Checkpoints(ctx context.Context, game string, save games.Save) ([]games.Checkpoint, error) {
	if save == games.EventSave {
		f.calls <- "points event"
		return f.eventPoints, f.wait(ctx)
	}
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.points, f.liveState.err
}

func (f liveGame) Events(ctx context.Context, game string) (games.EventList, error) {
	return games.EventList{Events: f.events, EventSave: true}, f.wait(ctx)
}

func (f liveGame) SaveBackups(ctx context.Context, _ string) ([]games.SaveBackup, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.copies, nil
}

func (f liveGame) Prepare(ctx context.Context, id, request string, options games.LaunchOptions) (games.Launch, error) {
	f.mu.Lock()
	f.open++
	f.most = max(f.most, f.open)
	err := f.starts
	f.mu.Unlock()
	launch, _ := f.extrasFixture.Prepare(ctx, id, request, options)
	time.Sleep(2 * time.Millisecond)
	if err != nil {
		f.set(func(s *liveState) { s.open-- })
	}
	return launch, err
}

func (f liveGame) Cancel(context.Context, string) error {
	time.Sleep(2 * time.Millisecond)
	f.set(func(s *liveState) { s.open-- })
	return nil
}

// rest waits until the page has not changed for a while.
func (r eventRun) rest() {
	r.t.Helper()
	waitFor(r.t, "a page that rests", func() bool {
		shown := r.screen.Shown()
		time.Sleep(60 * time.Millisecond)
		return r.screen.Shown() == shown && len(r.actions) == 0
	})
	r.tap()
}

// rowsBack waits until the checkpoints replace "Welcome back", which has a row in
// focus too but takes no OK.
func (r eventRun) rowsBack() {
	r.t.Helper()
	waitFor(r.t, "the end of the return", func() bool {
		return !r.writtenAt(theme.GameListTop, theme.Height, theme.Left+theme.GameListTextLeft, theme.EventMuted, "Welcome back")
	})
	r.rest()
}

// A key can come before an answer, while that is on its way to the screen, or
// after it. An OK only ever means what the player saw.
func TestKeysAroundAnAnswer(t *testing.T) {
	const start, event = "launch g auto ", "launch g auto  event"
	right, down, up, ok := input.Right, input.Down, input.Up, input.OK
	toPoints := func(r eventRun) { r.tap(right); r.page(ok); r.rest() }
	newer := func(s *liveState) { s.points = []games.Checkpoint{autoPoint(0), manualPoint(2)} }
	gone := func(s *liveState) { s.points = s.points[:1] }
	fails := func(s *liveState) { s.err = games.ErrHostOffline }
	for name, test := range map[string]struct {
		reach                 func(eventRun) // before the lists wait
		open                  []input.Kind   // and after that
		change                func(*liveState)
		keys                  []input.Kind
		before, during, after string
	}{
		"first look, Start":       {nil, []input.Kind{ok}, nil, []input.Kind{ok}, start, start, start},
		"first look, new card":    {nil, []input.Kind{ok}, nil, []input.Kind{right, right, ok}, start, "", "points event"},
		"first look, up and down": {nil, []input.Kind{ok}, nil, []input.Kind{up, down, ok}, start, start, start},
		"event save": {func(r eventRun) { r.page(ok); r.rest(); r.tap(right, right) }, []input.Kind{ok}, nil,
			[]input.Kind{ok}, event, event, event},
		"checkpoints, same":       {func(r eventRun) { r.page(ok); r.rest() }, []input.Kind{right, ok}, nil, []input.Kind{down, ok}, "", "launch g auto p2", "launch g auto p2"},
		"checkpoints, newer":      {func(r eventRun) { r.page(ok); r.rest() }, []input.Kind{right, ok}, newer, []input.Kind{ok}, "", "", "launch g auto p0"},
		"checkpoints, other row":  {func(r eventRun) { r.page(ok); r.rest() }, []input.Kind{right, ok}, newer, []input.Kind{down, ok}, "", "", "launch g auto p2"},
		"checkpoints, row gone":   {func(r eventRun) { r.page(ok); r.rest() }, []input.Kind{right, ok}, gone, []input.Kind{down, ok}, "", "", "launch g auto p1"},
		"checkpoints, no answer":  {func(r eventRun) { r.page(ok); r.rest() }, []input.Kind{right, ok}, fails, []input.Kind{ok}, "", "", ""},
		"after a game, same":      {func(r eventRun) { r.page(ok); r.rest(); toPoints(r) }, []input.Kind{ok}, nil, []input.Kind{down, ok}, "", "", "launch g auto p2"}, // the first picture has no rows
		"after a game, newer":     {func(r eventRun) { r.page(ok); r.rest(); toPoints(r) }, []input.Kind{ok}, newer, []input.Kind{ok}, "", "", "launch g auto p0"},
		"focus falls to Start":    {func(r eventRun) { r.page(ok); r.rest(); toPoints(r) }, []input.Kind{input.Back}, fails, []input.Kind{ok}, "", "", start},
		"backups, same":           {func(r eventRun) { r.page(ok); r.rest(); r.tap(down, right) }, []input.Kind{ok}, nil, []input.Kind{ok}, "", "asks", "asks"},
		"backups, another on top": {func(r eventRun) { r.page(ok); r.rest(); r.tap(down, right) }, []input.Kind{ok}, func(s *liveState) { s.copies = append([]games.SaveBackup{{ID: "b0", Created: testNow}}, s.copies...) }, []input.Kind{ok}, "", "", "asks"},
	} {
		for i, want := range []string{test.before, test.during, test.after} {
			t.Run(name+[]string{", before", ", during", ", after"}[i], func(t *testing.T) {
				t.Parallel()
				f := testLive()
				r := startVisit(t, f, f.extrasFixture, visitOptions{})
				if test.reach != nil {
					test.reach(r)
				}
				r.rest()
				hold := make(chan struct{})
				f.set(func(s *liveState) { s.hold = hold })
				for _, key := range test.open {
					if key == ok || key == input.Back {
						r.turn(key)
					} else {
						r.tap(key)
					}
					r.rest()
				}
				for len(r.calls) > 0 {
					<-r.calls // the game before
				}
				send := func() { r.sendAt(time.Now(), test.keys...) }
				answer := func() {
					f.set(func(s *liveState) {
						if test.change != nil {
							test.change(s)
						}
						s.hold = nil
					})
					close(hold)
				}
				switch i {
				case 0:
					send()
				case 1:
					r.beforePage(send)
					answer()
				case 2:
					answer()
					r.frame()
					r.rowsBack()
					send()
				}
				switch want {
				case "":
					r.quiet()
					if strings.HasPrefix(name, "backups") && r.asks() {
						t.Error("asks")
					}
				case "asks":
					waitFor(t, "the question", r.asks)
				default:
					r.expect(want)
				}
				if i == 0 {
					close(hold)
				}
				r.actions <- input.Action{Kind: input.Home}
				r.left(true)
			})
		}
	}
}

// asks says that a question is on screen. It darkens the page.
func (r eventRun) asks() bool {
	at := image.Pt(theme.Left+theme.EventTextWidth/2, theme.GameListTop)
	return r.screen.Snapshot(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}).RGBAAt(at.X, at.Y) != theme.EventCardEdge &&
		!focusedAt(r.screen.Snapshot(display.Bounds()), theme.GameListTop, theme.GameListRowHeight)
}

func focusedAt(screen *image.RGBA, top, height int) bool {
	return focusedFrom(screen, theme.Left, top, height)
}

func focusedFrom(screen *image.RGBA, left, top, height int) bool {
	accent := gamescene.LookOf(gamescene.PlaceOf("gba"), gamescene.Page).Palette[theme.GameAccent]
	at := screen.RGBAAt(left, top+height/2)
	return at.R == accent.R && at.G == accent.G && at.B == accent.B
}

// okPress is what the TV showed at an OK. moved says that an arrow before it may still be on its way.
type okPress struct {
	screen *image.RGBA
	moved  bool
}

// saw says that the player had the focus on what a launch started. After a quick
// arrow the focus follows later, but the thing itself was there. After a problem
// that is the launch before, or the save that this one belongs to.
func (p okPress) saw(fonts *text.Fonts, launch, before string) bool {
	screen := p.screen
	focused := func(top, height int) bool { return p.moved || focusedAt(screen, top, height) }
	save, _ := strings.CutPrefix(launch, "launch g auto ")
	point, event := strings.CutSuffix(save, " event")
	offers := func(detail string) bool {
		top := theme.GamePageCards + theme.GamePageRow
		for _, left := range []int{theme.Left, theme.Left + theme.EventCardWidth + theme.EventCardGap} {
			if written(fonts, theme.MinText, screen, top+theme.EventCardHeight/2, top+theme.EventCardHeight, left+theme.EventCardTextLeft, theme.EventMuted, detail) {
				return p.moved || focusedFrom(screen, left, top, theme.EventCardHeight)
			}
		}
		return false
	}
	if before == launch && offers("Start it once more") ||
		point == "" && !event && offers("Your in-game save") || point == "" && event && offers("The event save") {
		return true
	}
	if point == "" {
		top, says := theme.GamePageCards, "From your in-game save"
		if event {
			top, says = top+theme.GamePageRow, "From the event save"
		}
		return focused(top, theme.EventCardHeight) &&
			written(fonts, theme.MinText, screen, top, top+theme.EventCardHeight, theme.Left+theme.EventCardTextLeft, theme.EventMuted, says)
	}
	var n int
	fmt.Sscanf(point, "p%d", &n)
	for row := range theme.GameListRows {
		top := theme.GameListTop + row*theme.GameListRow
		y := top + theme.GameListWhen
		if focused(top, theme.GameListRowHeight) && written(fonts, theme.MinText, screen, y, y+1, theme.Left+theme.GameListTextLeft, theme.EventMuted, pointTime(n).Format("Today 15:04")) {
			return true
		}
	}
	return false
}

// Keys, answers, errors, Back and streams come in any order. Whatever happens,
// a game that starts is the one that the player saw and chose, one reservation is
// open at most, and a start works in the end.
func TestAnyOrderOfKeysAndAnswers(t *testing.T) {
	var launches atomic.Int32
	t.Run("seeds", func(t *testing.T) {
		for seed := range uint64(12) {
			t.Run(fmt.Sprint(seed), func(t *testing.T) { t.Parallel(); launches.Add(int32(anyOrder(t, seed, 40))) })
		}
	})
	if launches.Load() < 3 {
		t.Error("only", launches.Load(), "games started")
	}
}

func anyOrder(t *testing.T, seed uint64, steps int) (launches int) {
	random := rand.New(rand.NewPCG(seed, 7))
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	f := testLive()
	f.streams = make(chan struct{}, 100)
	g := testGames(t, f.extrasFixture)
	g.catalog, g.limit = f, 10*time.Second
	g.client, err = games.New(games.Options{Host: "wolf", Executable: "true", Handoff: func(func() error) error { <-f.streams; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	begin := func() eventRun {
		r := startVisit(t, f, f.extrasFixture, visitOptions{games: &g})
		go func() {
			for {
				select {
				case <-r.screen.fullFrames:
				case <-t.Context().Done():
					return
				}
			}
		}()
		return r
	}
	r, last := begin(), 100
	var log []string  // for a failure
	var before string // the launch before
	var pressed []okPress
	var waiting []input.Action
	var hold chan struct{}
	release := func() {
		if hold != nil {
			f.set(func(s *liveState) { s.hold = nil })
			close(hold)
			hold = nil
		}
	}
	check := func() {
		for len(r.calls) > 0 {
			call := <-r.calls
			if !strings.HasPrefix(call, "launch") {
				continue
			}
			// A later OK can start the next game.
			at := slices.IndexFunc(pressed, func(ok okPress) bool { return ok.saw(fonts, call, before) })
			if at < 0 {
				t.Fatalf("%q was not under the focus at any of %d OKs\n%s", call, len(pressed), strings.Join(log, "\n"))
			}
			launches, pressed, before = launches+1, pressed[at+1:], call
		}
	}
	// The loop takes the second of these only after it has drawn the keys before.
	settled := func() bool {
		if len(waiting) > 0 {
			return false
		}
		r.actions <- input.Action{}
		r.actions <- input.Action{}
		for range 25 {
			if len(r.actions) == 0 {
				return true
			}
			time.Sleep(time.Millisecond)
		}
		return false
	}
	press := func(kind input.Kind) {
		moved := kind == input.OK && !settled()
		// The picture and the time have to belong together.
		for {
			shown := r.screen.Shown()
			screen := r.screen.Snapshot(display.Bounds())
			action := input.Action{Kind: kind, At: time.Now()}
			if r.screen.Shown() == shown {
				if waiting = append(waiting, action); kind == input.OK {
					pressed = append(pressed, okPress{screen, moved})
				}
				return
			}
		}
	}
	flush := func() {
		for _, action := range waiting {
			r.actions <- action
		}
		waiting = nil
	}
	arrows := []input.Kind{input.Right, input.Down, input.Down, input.Left, input.Up}
	if seed%2 == 1 {
		// Back on the cards, while they load, with the focus on Checkpoints.
		edge := func(column, top int, want color.Color) func() bool {
			return func() bool {
				at := image.Pt(theme.Left+column*(theme.EventCardWidth+theme.EventCardGap), top)
				got := r.screen.Snapshot(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}).RGBAAt(at.X, at.Y)
				return got == color.RGBAModel.Convert(want)
			}
		}
		accent := gamescene.LookOf(gamescene.PlaceOf("gba"), gamescene.Page).Palette[theme.GameAccent]
		card, row := theme.GamePageCards+theme.EventCardHeight/2, theme.GameListTop+theme.GameListRowHeight/2
		r.actions <- input.Action{Kind: input.OK}
		waitFor(t, "the cards", edge(1, card, theme.EventCardEdge))
		r.actions <- input.Action{Kind: input.Right}
		waitFor(t, "the focus on Checkpoints", edge(1, card, accent))
		r.actions <- input.Action{Kind: input.OK}
		waitFor(t, "the checkpoints", edge(0, row, accent))
		hold = make(chan struct{})
		f.set(func(s *liveState) { s.hold = hold })
		r.actions <- input.Action{Kind: input.Back}
		r.rest()
	}
	for range steps {
		r.clock.Add(int64(time.Second)) // the animation of an event ends
		step := random.IntN(20)
		log = append(log, fmt.Sprint(step))
		switch {
		case step < 5:
			press(arrows[random.IntN(len(arrows))])
		case step < 11:
			if press(input.OK); random.IntN(2) == 0 {
				flush()
				time.Sleep(40 * time.Millisecond)
			}
		case step < 12 && random.IntN(2) == 0:
			press(input.Back)
		case step < 13 && random.IntN(2) == 0:
			press([]input.Kind{input.Home, input.Stop, input.Back}[random.IntN(3)])
		case step < 14:
			flush()
		case step < 15 && hold == nil:
			hold = make(chan struct{})
			f.set(func(s *liveState) { s.hold = hold })
		case step < 18:
			last--
			kind, lose, busy := random.IntN(4), random.IntN(5) == 0, random.IntN(3) == 0
			failure := []error{games.ErrSessionBusy, games.ErrCatalogOffline, games.ErrCheckpointMissing, games.ErrCheckpointOld, games.ErrGameMissing}[random.IntN(5)]
			f.set(func(s *liveState) {
				s.err, s.starts = nil, nil
				if lose {
					s.err = games.ErrHostOffline
				}
				if busy {
					s.starts = failure
				}
				switch kind {
				case 0:
					s.points = nil
				case 1:
					s.points = []games.Checkpoint{autoPoint(last)}
				default:
					s.points = []games.Checkpoint{autoPoint(last), manualPoint(2)}
				}
			})
			release()
		default:
			f.streams <- struct{}{}
		}
		if random.IntN(2) == 0 { // keys and answers meet
			flush()
			time.Sleep(time.Duration(random.IntN(40)) * time.Millisecond)
		}
		check()
		select {
		case err := <-r.done:
			if err != nil {
				t.Fatal(err)
			}
			waiting, pressed = nil, nil
			r = begin()
		default:
		}
	}
	// Everything settles, and then a game starts.
	flush()
	release()
	f.set(func(s *liveState) { s.err, s.starts = nil, nil })
	left, limit := false, time.Now().Add(30*time.Second) // a busy Mac draws slowly
	for !left {
		if time.Now().After(limit) {
			t.Fatal("still on a page")
		}
		if len(f.streams) == 0 {
			f.streams <- struct{}{}
		}
		if len(r.actions) == 0 {
			r.actions <- input.Action{Kind: input.Back}
		}
		r.clock.Add(int64(time.Second))
		time.Sleep(10 * time.Millisecond)
		check()
		select {
		case err := <-r.done:
			if err != nil {
				t.Fatal(err)
			}
			left = true
		default:
		}
	}
	for len(f.streams) > 0 {
		<-f.streams
	}
	r = begin()
	r.actions <- input.Action{Kind: input.OK}
	r.rest()
	r.actions <- input.Action{Kind: input.OK}
	assertReceived(t, r.calls, "launch g auto ")
	f.streams <- struct{}{}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.most != 1 {
		t.Error(f.most, "reservations at once")
	}
	return launches
}

// twoFaced is cancelled right after somebody looked.
type twoFaced struct {
	context.Context
	looks int
}

func (c *twoFaced) Err() error {
	if c.looks++; c.looks > 1 {
		return context.Canceled
	}
	return nil
}

// A start that is cancelled while it gets its turn must not keep that.
func TestCancelledStartGivesItsTurnBack(t *testing.T) {
	turn := make(gameTurn, 1)
	if err := turn.take(&twoFaced{Context: context.Background()}); (err == nil) != (len(turn) == 1) {
		t.Fatalf("%v with %d turns", err, len(turn))
	}
	turn = make(gameTurn, 1)
	for range 3000 {
		turn <- struct{}{}
		ctx, cancel := context.WithCancel(t.Context())
		took := make(chan error, 1)
		go func() { took <- turn.take(ctx) }()
		go turn.leave()
		cancel()
		if <-took == nil {
			turn.leave()
		}
		for range 1000 { // the other one leaves too
			if len(turn) == 0 {
				break
			}
			time.Sleep(10 * time.Microsecond)
		}
		if len(turn) != 0 {
			t.Fatal("the turn is lost")
		}
	}
	if err := turn.take(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// The tile that loads goes with an empty answer. OK then means no other game.
func TestOldOKWhenTheTileGoes(t *testing.T) {
	f := testList(12, 10)
	hold := make(chan struct{})
	f.set(func(s *listState) { s.tail, s.hold["/tail"] = true, hold })
	r := startConsole(t, f, shelfOptions{})
	r.quiet()
	r.tap(input.Down)
	f.requested(t, "/tail")
	r.tap(input.Right, input.Right, input.Right, input.Right, input.Right)
	pressed := time.Now()
	close(hold)
	r.quiet()
	r.sendAt(pressed, input.OK)
	r.quiet()
	r.sendAt(pressed, input.Left, input.OK)
	r.quiet()
	r.selects("g11")
}

// Settings was above Start before the other cards came, and still is.
func TestUpToTheHeaderPassesNewCards(t *testing.T) {
	f := fullExtras()
	held := holdExtras(f)
	opened := make(chan string, 1)
	r := startVisit(t, held, f, visitOptions{settings: func(context.Context) (bool, error) {
		opened <- "settings"
		return false, errors.New("closed")
	}})
	r.ok()
	r.frame()
	r.expect("checkpoints")
	r.tap()
	pressed := time.Now()
	close(held.open)
	r.frame()
	r.sendAt(pressed, input.Up, input.OK)
	assertReceived(t, opened, "settings")
}

// reloads opens the checkpoints that the page knew, while they load again. The
// answer comes with the function that it gives back.
func (r eventRun) reloads(f liveGame, points ...games.Checkpoint) (answer func()) {
	r.page(input.OK)
	r.rest()
	r.tap(input.Right)
	hold := make(chan struct{})
	f.set(func(s *liveState) { s.hold = hold })
	r.turn(input.OK)
	r.rest()
	return func() {
		f.set(func(s *liveState) { s.points, s.hold = points, nil })
		close(hold)
	}
}

func (r eventRun) focusOnRow(row int) {
	r.t.Helper()
	waitFor(r.t, fmt.Sprint("the focus on row ", row), func() bool {
		return focusedAt(r.screen.Snapshot(display.Bounds()), theme.GameListTop+row*theme.GameListRow, theme.GameListRowHeight)
	})
}

func startWithSettings(t *testing.T, f liveGame) (eventRun, chan string) {
	opened := make(chan string, 1)
	return startVisit(t, f, f.extrasFixture, visitOptions{settings: func(context.Context) (bool, error) {
		opened <- "settings"
		return false, nil
	}}), opened
}

// The old rows can be browsed. A start waits for the new ones.
func TestBrowseWhileCheckpointsReload(t *testing.T) {
	f := testLive()
	r, opened := startWithSettings(t, f)
	answer := r.reloads(f, autoPoint(0), manualPoint(2))
	r.tap(input.Down)
	r.focusOnRow(1)
	r.ok()
	r.quiet()
	r.tap(input.Up)
	r.focusOnRow(0)
	r.tap(input.Up, input.OK)
	assertReceived(t, opened, "settings")
	r.tap(input.Down, input.Down)
	r.focusOnRow(1)
	answer()
	r.frame()
	r.rest()
	r.ok()
	r.expect("launch g auto p2")
}

// The Checkpoints card goes, and with it the focus below or a card beside Start.
// Neither changes the way to Settings.
func TestHeaderKeepsItsOK(t *testing.T) {
	for name, test := range map[string]struct {
		before input.Kind
		old    []input.Kind
	}{"in the header": {input.Up, []input.Kind{input.OK}}, "on the way": {input.Left, []input.Kind{input.Up, input.OK}}} {
		t.Run(name, func(t *testing.T) {
			f := testLive()
			r, opened := startWithSettings(t, f)
			r.page(input.OK)
			r.rest()
			r.tap(input.Right)
			r.turn(input.OK)
			r.rest()
			hold := make(chan struct{})
			f.set(func(s *liveState) { s.hold, s.err = hold, games.ErrHostOffline })
			r.turn(input.Back)
			r.rest()
			r.tap(test.before)
			pressed := time.Now()
			close(hold)
			r.frame()
			r.sendAt(pressed, test.old...)
			assertReceived(t, opened, "settings")
		})
	}
}

// Two arrows wait. The first leads to a row that was there, the second does not.
func TestEachWaitingArrowCounts(t *testing.T) {
	f := testLive()
	f.points = []games.Checkpoint{autoPoint(1), manualPoint(2), manualPoint(3)}
	r := startVisit(t, f, f.extrasFixture, visitOptions{})
	answer := r.reloads(f, autoPoint(1), manualPoint(2), manualPoint(4))
	r.beforePage(func() { r.sendAt(time.Now(), input.Down, input.Down) })
	answer()
	r.frame()
	r.rest()
	r.focusOnRow(1)
	r.ok()
	r.expect("launch g auto p2")
}

// A held arrow takes two rows at once here, and the second one is new.
func TestHeldArrowStopsAtNewRows(t *testing.T) {
	f := testLive()
	before := []games.Checkpoint{autoPoint(1)}
	for n := 2; n <= theme.EventHoldSteps+4; n++ {
		before = append(before, manualPoint(n))
	}
	after := slices.Clone(before)
	after[theme.EventHoldSteps+1] = manualPoint(40)
	f.points = before
	r := startVisit(t, f, f.extrasFixture, visitOptions{})
	answer := r.reloads(f, after...)
	held := input.Action{Kind: input.Down, Repeat: true, PossibleTap: true}
	r.tap(input.Down)
	for range theme.EventHoldSteps - 2 {
		r.actions <- held
		r.tap()
	}
	held.At = time.Now()
	answer()
	r.frame()
	r.actions <- held
	r.rest()
	r.ok()
	r.expect(fmt.Sprint("launch g auto p", theme.EventHoldSteps))
}

// The matches can go without a key. An old OK then types no letter.
func TestSightOfTheKeyboard(t *testing.T) {
	at := func(second int) time.Time { return testNow.Add(time.Duration(second) * time.Second) }
	page := func(key string) *gamehome.State {
		state := &gamehome.State{}
		state.Rows[gamehome.Matches] = []gamehome.Item{{Key: key}}
		return state
	}
	key := func(kind input.Kind) input.Action { return input.Action{Kind: kind} }
	r := &catalogRoute{search: &catalogSearch{inResults: true}, page: catalogPage{gameHome: page("a")}, focus: 1}
	var seen sight
	seen.see(1, r, at(0))
	r.search.inResults = false
	seen.see(1, r, at(10))
	if !seen.early(r, key(input.OK), at(5), headerNone, time.Time{}) {
		t.Error("an OK for the matches went to the keyboard")
	}
	if seen.early(r, key(input.OK), at(11), headerNone, time.Time{}) {
		t.Error("the keyboard takes no OK")
	}
	r.page.gameHome = page("b")
	seen.see(1, r, at(20))
	for _, kind := range []input.Kind{input.Right, input.OK, input.Down} {
		if seen.early(r, key(kind), at(15), headerNone, time.Time{}) {
			t.Error("new matches hold up the letters", kind)
		}
	}
	for next := -1; next != r.search.key; {
		next, r.search.key = r.search.key, searchkeys.Move(r.search.key, input.Down)
	}
	if !seen.early(r, key(input.Down), at(15), headerNone, time.Time{}) || !seen.early(r, key(input.OK), at(15), headerNone, time.Time{}) {
		t.Error("an old Down and its OK count")
	}
}

// A new tile takes the place that an old Right was for.
func TestSightOfANewTile(t *testing.T) {
	page := func(keys ...string) *gamehome.State {
		state := &gamehome.State{}
		for _, key := range keys {
			state.Rows[gamehome.Recent] = append(state.Rows[gamehome.Recent], gamehome.Item{Key: key})
		}
		return state
	}
	r := &catalogRoute{page: catalogPage{gameHome: page("a", "b")}, focus: 1}
	var seen sight
	seen.see(1, r, testNow)
	r.page.gameHome = page("a", "new", "b")
	seen.see(1, r, testNow.Add(2*time.Second))
	if !seen.early(r, input.Action{Kind: input.Right}, testNow.Add(time.Second), headerNone, time.Time{}) {
		t.Error("an old Right goes to the new tile")
	}
}
