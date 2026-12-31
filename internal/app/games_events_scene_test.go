package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// eventDisplay remembers how far the bar ever came.
type eventDisplay struct {
	*catalogPaintDisplay
	bar, most atomic.Int32 // percent, or -1 without a bar
	parts     atomic.Int32
	shown     atomic.Pointer[func()] // runs once, after the next full page
	coming    atomic.Pointer[func()] // the same, just before it
}

func (d *eventDisplay) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	bar := int32(barPercent(frame))
	d.bar.Store(bar)
	d.most.Store(max(d.most.Load(), bar))
	if len(regions) != 1 || regions[0] != display.Bounds() {
		d.parts.Add(1)
	}
	if len(regions) == 1 && regions[0] == display.Bounds() {
		if then := d.coming.Swap(nil); then != nil {
			(*then)()
		}
		if then := d.shown.Swap(nil); then != nil {
			defer (*then)()
		}
	}
	return d.catalogPaintDisplay.Present(frame, regions...)
}

// barPercent looks for the row where the bar runs from edge to edge.
func barPercent(frame *image.RGBA) int {
	left := (theme.Width-theme.EventDialogWidth)/2 + theme.EventDialogPad
	right := theme.Width - left
	accent := theme.EventAurora.Accent
	for y := theme.Height / 2; y < theme.EventCardTop+theme.EventCardHeight; y++ {
		filled := 0
		for x := left; x < right; x++ {
			switch frame.RGBAAt(x, y) {
			case accent:
				filled++
				continue
			case theme.EventBarTrack:
				continue
			}
			filled = -1
			break
		}
		if filled >= 0 {
			return (filled*100 + (right-left)/2) / (right - left)
		}
	}
	return -1
}

type eventRun struct {
	extrasRun
	shown *eventDisplay
	clock *atomic.Int64
	home  chan bool
}

// slowApply holds the answer of an apply until the test lets it go.
type slowApply struct {
	extrasFixture
	gate    chan struct{}
	applied chan struct{}
}

func (f slowApply) ApplyEvent(ctx context.Context, game, event, digest string) (string, error) {
	collect, err := f.extrasFixture.ApplyEvent(ctx, game, event, digest)
	<-f.gate
	defer close(f.applied)
	return collect, errors.Join(err, ctx.Err())
}

func newSlowApply(f extrasFixture) slowApply {
	return slowApply{f, make(chan struct{}), make(chan struct{})}
}

func startEvents(t *testing.T, catalog games.Catalog, f extrasFixture, animated, motion bool, settings ...func(context.Context) (bool, error)) eventRun {
	t.Helper()
	r := beforeEvents(t, catalog, f, animated, motion, settings...)
	r.page(input.OK)
	return r
}

// beforeEvents stops on the page with the link to the events.
func beforeEvents(t *testing.T, catalog games.Catalog, f extrasFixture, animated, motion bool, settings ...func(context.Context) (bool, error)) eventRun {
	t.Helper()
	g := testGames(t, f)
	g.catalog = catalog
	screen := &eventDisplay{catalogPaintDisplay: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)}}
	r := eventRun{shown: screen, clock: new(atomic.Int64), home: make(chan bool, 1), extrasRun: extrasRun{t: t,
		screen: screen.catalogPaintDisplay, actions: make(chan input.Action, 20), done: make(chan error, 1), calls: f.calls}}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	settings = append(settings, nil)
	go func() {
		home, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions, settings: settings[0],
			musicBackdrop: func() bool { return animated }, allowBackdropMotion: func() bool { return motion },
			now: func() time.Time { return testNow.Add(time.Duration(r.clock.Load())) },
		}).run(ctx, "Games", func(ctx context.Context) (catalogPage, error) {
			return catalogPage{title: "Games", entries: []catalogEntry{link("Events", "", g.events(mainEntry, nil))}}, nil
		})
		r.home <- home
		r.done <- err
	}()
	r.screen.waitForPage(t)
	return r
}

func auroraExtras() extrasFixture {
	f := testExtras()
	f.events = []games.Event{{ID: "aurora-ticket", Title: "Aurora Ticket", Detail: "Queue the ticket."}}
	return f
}

func (r eventRun) at(passed time.Duration) { r.clock.Store(int64(passed)) }

func (r eventRun) waitBar(percent int) {
	r.t.Helper()
	waitFor(r.t, fmt.Sprintf("the bar at %d percent", percent), func() bool { return int(r.shown.bar.Load()) == percent })
}

// waitAdded waits for the last stage, which shows that the loop took the answer
// of the server. The clock must stand at or after the end of the early stages.
func (r eventRun) waitAdded() {
	r.t.Helper()
	fonts, err := text.New()
	if err != nil {
		r.t.Fatal(err)
	}
	const label = "Event added"
	want := image.NewRGBA(image.Rect(0, 0, fonts.Width(theme.EventStatusText, label), theme.EventStatusText+theme.EventStatusText/3))
	draw.Draw(want, want.Rect, image.NewUniform(theme.EventDialog), image.Point{}, draw.Src)
	fonts.Draw(want, image.Pt(0, theme.EventStatusText), theme.EventStatusText, theme.EventMuted, label)
	left := (theme.Width-theme.EventDialogWidth)/2 + theme.EventDialogPad
	waitFor(r.t, "the confirmed stage", func() bool {
		shown := r.screen.Snapshot(image.Rect(left, theme.Height/2, left+want.Rect.Dx(), theme.EventCardTop+theme.EventCardHeight))
		return bytes.Contains(shown.Pix, want.Pix)
	})
}

// apply confirms the review and waits for the first frame of the animation.
func (r eventRun) apply() {
	r.t.Helper()
	r.page(input.OK)
	r.expect("preview " + mainEntry.ID + " aurora-ticket")
	confirmable()
	r.actions <- input.Action{Kind: input.OK}
	r.frame()
	r.expect("apply " + mainEntry.ID + " aurora-ticket digest")
}

// ready moves the clock until the last dialog shows, however late the loop
// noticed the answer.
func (r eventRun) ready() {
	r.t.Helper()
	for range 50 {
		r.clock.Add(int64(time.Second))
		select {
		case <-r.screen.fullFrames:
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	r.t.Fatal("the animation has no end")
}

func (r eventRun) left(home bool) {
	r.t.Helper()
	select {
	case err := <-r.done:
		if got := <-r.home; err != nil || got != home {
			r.t.Fatal(got, err)
		}
	case <-time.After(3 * time.Second):
		r.t.Fatal("still on the page")
	}
}

// still fails when another full page appears.
func (r eventRun) still() {
	r.t.Helper()
	r.quiet()
	if len(r.screen.fullFrames) != 0 {
		r.t.Fatal("the page changed")
	}
}

func TestEventSlowServer(t *testing.T) {
	f := auroraExtras()
	slow := newSlowApply(f)
	r := startEvents(t, slow, f, true, true)
	r.apply()
	r.at(time.Minute)
	r.waitBar(theme.EventVerifyPercent)
	// Nothing but Home counts now, and the change is not sent again.
	for _, key := range []input.Action{{Kind: input.Back}, {Kind: input.OK}, {Kind: input.OK, Repeat: true}, {Kind: input.Left}, {Kind: input.Up}} {
		r.actions <- key
	}
	r.still()
	close(slow.gate)
	r.waitAdded()
	r.still()
	if most := r.shown.most.Load(); most != theme.EventVerifyPercent {
		t.Fatal("the bar was at", most)
	}
	r.at(time.Minute + theme.EventDoneFill)
	r.waitBar(100)
	r.still()
	r.at(2 * time.Minute)
	r.frame()                                 // ready
	r.actions <- input.Action{Kind: input.OK} // too early
	r.still()
	confirmable()
	r.press(input.Action{Kind: input.OK, Repeat: true})
	r.page(input.OK) // Done
	r.back(1)
	r.finish()
}

func TestEventFastServerPlaysToTheEnd(t *testing.T) {
	f := auroraExtras()
	r := startEvents(t, f, f, true, true)
	r.apply()
	r.at(theme.EventCheckTime + theme.EventAddTime)
	r.waitBar(theme.EventAddPercent)
	r.still()
	early := theme.EventCheckTime + theme.EventAddTime + theme.EventVerifyTime
	r.at(early)
	r.waitAdded()
	r.at(early + theme.EventDoneFill)
	r.waitBar(100)
	r.at(early + theme.EventDoneTime - time.Millisecond)
	r.still()
	r.at(early + theme.EventDoneTime)
	r.frame()
	r.back(2)
	r.finish()
}

func TestEventErrorStopsTheAnimation(t *testing.T) {
	f := auroraExtras()
	f.changeErr = errors.New("The save changed. Open the preview again.")
	r := startEvents(t, f, f, true, true)
	r.apply()
	// The clock stands still, so nothing waits for the animation.
	r.frame()
	r.still()
	if most := r.shown.most.Load(); most != 0 || r.shown.bar.Load() != -1 {
		t.Fatal("the bar was at", most)
	}
	confirmable()
	r.page(input.OK) // Back to events
	r.back(1)
	r.finish()
}

func TestEventHomeAndBack(t *testing.T) {
	for _, step := range []string{"browse", "review", "apply", "ready"} {
		t.Run(step, func(t *testing.T) {
			f := auroraExtras()
			slow := newSlowApply(f)
			r := startEvents(t, slow, f, true, true)
			levels := 2
			switch step {
			case "browse":
				levels = 1
			case "review":
				r.page(input.OK)
				r.expect("preview " + mainEntry.ID + " aurora-ticket")
			case "apply":
				r.apply()
				r.actions <- input.Action{Kind: input.Home}
				r.left(true)
				if changes.TryLock() {
					changes.Unlock()
					t.Fatal("nothing waits for the change")
				}
				close(slow.gate)
				<-slow.applied
				if err := settled(t.Context()); err != nil {
					t.Fatal(err)
				}
				return
			case "ready":
				r.apply()
				close(slow.gate)
				<-slow.applied
				r.ready()
			}
			r.back(levels)
			r.page(input.OK) // the events once more
			r.actions <- input.Action{Kind: input.Home}
			r.left(true)
		})
	}
}

func TestEventCancel(t *testing.T) {
	f := auroraExtras()
	skipFullMinute()
	r := startEvents(t, f, f, false, true)
	r.page(input.OK)
	r.expect("preview " + mainEntry.ID + " aurora-ticket")
	confirmable()
	r.shown.parts.Store(0)
	r.actions <- input.Action{Kind: input.Left}
	waitFor(t, "the moved focus", func() bool { return r.shown.parts.Load() == 1 })
	for range 5 { // a held key at the edge
		r.actions <- input.Action{Kind: input.Left, Repeat: true}
	}
	r.still()
	if parts := r.shown.parts.Load(); parts > 1 {
		t.Fatal(parts, "frames for one move")
	}
	r.page(input.OK)
	r.back(1)
	r.finish()
}

func TestEventStartsTheEventSave(t *testing.T) {
	f := auroraExtras()
	r := startEvents(t, f, f, false, true)
	r.apply()
	r.ready()
	confirmable()
	r.actions <- input.Action{Kind: input.Left}
	r.page(input.OK) // the page of the event save
	r.expect("checkpoints event")
	r.page(input.OK)
	r.expect("launch "+mainEntry.ID+" auto  event", "checkpoints event")
	r.back(3)
	r.finish()
}

func TestEventSelection(t *testing.T) {
	for count := 1; count <= 6; count++ {
		f := testExtras()
		for i := range count {
			f.events = append(f.events, games.Event{ID: fmt.Sprint("e", i), Title: strings.Repeat("Long name ", 6), Detail: strings.Repeat("Detail ", 11)})
		}
		r := startEvents(t, f, f, false, true)
		first := r.screen.Snapshot(display.Bounds())
		r.actions <- input.Action{Kind: input.Left} // stays on the page
		for range count - 1 {
			r.press(input.Action{Kind: input.Right})
		}
		r.actions <- input.Action{Kind: input.Right} // stays on the last one
		r.actions <- input.Action{Kind: input.Down}
		r.page(input.OK)
		r.expect(fmt.Sprintf("preview %s e%d", mainEntry.ID, count-1))
		r.back(1)
		for range count - 1 {
			r.press(input.Action{Kind: input.Left})
		}
		if !bytes.Equal(first.Pix, r.screen.Snapshot(display.Bounds()).Pix) {
			t.Fatal("the first event looks different")
		}
		r.back(1)
		r.finish()
	}
}

func TestEventMotion(t *testing.T) {
	for name, tc := range map[string]struct{ animated, motion, moves bool }{
		"on": {true, true, true}, "off": {false, true, false}, "dimmed": {true, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			skipFullMinute()
			f := auroraExtras()
			r := startEvents(t, f, f, tc.animated, tc.motion)
			r.shown.parts.Store(0)
			time.Sleep(5 * theme.EventFrame)
			// The clock in the header can change once.
			if parts := r.shown.parts.Load(); parts > 1 != tc.moves {
				t.Fatal(parts, "frames")
			}
		})
	}
}

func TestEventWithoutAnimation(t *testing.T) {
	f := auroraExtras()
	slow := newSlowApply(f)
	r := startEvents(t, slow, f, false, true)
	r.apply()
	r.waitBar(theme.EventCheckPercent)
	r.at(time.Minute)
	r.waitBar(theme.EventVerifyPercent)
	r.still()
	close(slow.gate)
	r.waitBar(100)
	r.at(2 * time.Minute)
	r.frame()
	r.back(2)
	r.finish()
}

// A dialog that something covered must be read again
// before OK counts.
func TestCoveredConfirmNeedsAnotherMoment(t *testing.T) {
	for _, page := range []string{"event", "restore", "remove"} {
		for _, cover := range []string{"settings", "saver"} {
			t.Run(page+" "+cover, func(t *testing.T) {
				f := auroraExtras()
				f.backups = []games.SaveBackup{{ID: "b", Created: testNow, Reason: "event"}}
				g := testGames(t, f)
				loader := map[string]catalogLoader{
					"event": g.events(mainEntry, nil), "restore": g.backups(mainEntry),
					"remove": func(context.Context) (catalogPage, error) {
						return g.startPage(mainEntry, games.MainSave, nil, gameExtras{}, func(context.Context) error { f.calls <- "remove"; return errors.New("Not now") }), nil
					},
				}[page]
				screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)}
				r := extrasRun{t: t, screen: screen, actions: make(chan input.Action, 20), done: make(chan error, 1), calls: f.calls}
				var woken atomic.Pointer[time.Time]
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				go func() {
					_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions,
						settings: func(context.Context) (bool, error) {
							// The key arrives while the page is on its way back.
							r.actions <- input.Action{Kind: input.OK}.Now()
							return false, nil
						},
						woken: func() time.Time {
							if at := woken.Load(); at != nil {
								return *at
							}
							return time.Time{}
						},
					}).run(ctx, "Games", loader)
					r.done <- err
				}()
				screen.waitForPage(t)
				if page == "event" {
					r.page(input.OK)
					r.expect("preview " + mainEntry.ID + " aurora-ticket")
				} else {
					if page == "remove" {
						r.move(input.Right)
					}
					r.actions <- input.Action{Kind: input.OK}
					r.frame()
					r.move(input.Right) // Cancel has the focus
				}
				confirmable()
				if cover == "settings" {
					r.actions <- input.Action{Kind: input.Menu}
					r.frame()
				} else {
					now := time.Now()
					woken.Store(&now)
					r.actions <- input.Action{Kind: input.OK}.Now()
				}
				r.quiet()
				confirmable()
				r.actions <- input.Action{Kind: input.OK}.Now()
				r.expect(map[string]string{"event": "apply " + mainEntry.ID + " aurora-ticket digest",
					"restore": "restore " + mainEntry.ID + " b", "remove": "remove"}[page])
			})
		}
	}
}

// overlapping answers two previews only once both were asked.
type overlapping struct {
	extrasFixture
	asked chan struct{}
	count *atomic.Int32
}

func (f overlapping) PreviewEvent(context.Context, string, string) (games.EventPreview, error) {
	n := f.count.Add(1)
	if n == 2 {
		close(f.asked)
	}
	<-f.asked
	return games.EventPreview{Digest: "digest", Title: "Aurora Ticket", Changes: []string{"Adds a ticket."}, Collect: fmt.Sprint("Harbor ", n)}, nil
}

func TestOverlappingPreviewsStayApart(t *testing.T) {
	f := auroraExtras()
	g := testGames(t, f)
	g.catalog = overlapping{f, make(chan struct{}), new(atomic.Int32)}
	events, err := g.events(mainEntry, nil)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	texts := make(chan string, 2)
	for range 2 {
		go func() {
			page, _ := events.entries[0].open(t.Context())
			texts <- page.scene.Collect
		}()
	}
	if a, b := <-texts, <-texts; a == b {
		t.Fatal("both dialogs say", a)
	}
}

type tooLong struct{ extrasFixture }

func (tooLong) PreviewEvent(context.Context, string, string) (games.EventPreview, error) {
	long := strings.Repeat("⸻", 100)
	return games.EventPreview{Digest: "digest", Title: "Aurora Ticket", Changes: []string{long, long, long, long}, Collect: long}, nil
}

func TestUnreadableReviewCannotBeConfirmed(t *testing.T) {
	f := auroraExtras()
	r := startEvents(t, tooLong{f}, f, false, true)
	r.page(input.OK)
	confirmable()
	r.page(input.OK) // only Retry
	r.quiet()
	r.back(2)
	r.finish()
}

// secondTry fails the first preview and holds the next one.
type secondTry struct {
	extrasFixture
	asked *atomic.Int32
	gate  chan struct{}
}

func (f secondTry) PreviewEvent(ctx context.Context, game, event string) (games.EventPreview, error) {
	if f.asked.Add(1) == 1 {
		return games.EventPreview{}, errors.New("Events are not available right now")
	}
	<-f.gate
	return f.extrasFixture.PreviewEvent(ctx, game, event)
}

func TestReviewTakesTheKeysFromTheHeader(t *testing.T) {
	f := auroraExtras()
	catalog := secondTry{f, new(atomic.Int32), make(chan struct{})}
	var opened atomic.Bool
	r := startEvents(t, catalog, f, false, true, func(context.Context) (bool, error) {
		opened.Store(true)
		return false, nil
	})
	r.page(input.OK) // the error
	r.actions <- input.Action{Kind: input.OK}
	r.frame() // Retry loads
	r.shown.parts.Store(0)
	r.actions <- input.Action{Kind: input.Up}
	waitFor(t, "the header", func() bool { return r.shown.parts.Load() > 0 })
	close(catalog.gate)
	r.frame()
	r.expect("preview " + mainEntry.ID + " aurora-ticket")
	confirmable()
	r.actions <- input.Action{Kind: input.Left}
	r.page(input.OK) // Cancel
	r.quiet()
	if opened.Load() {
		t.Fatal("OK went to the header")
	}
	r.back(1)
	r.finish()
}
