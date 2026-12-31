package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
)

func groupedExtras(tickets, pokemon, eggs, others int) extrasFixture {
	f := testExtras()
	for _, set := range []struct {
		name  string
		group games.EventGroup
		count int
	}{{"t", games.EventTickets, tickets}, {"p", games.EventPokemon, pokemon}, {"g", games.EventEggs, eggs}, {"o", "", others}} {
		for i := range set.count {
			f.events = append(f.events, games.Event{ID: fmt.Sprint(set.name, i), Title: fmt.Sprint(set.name, i), Detail: "Level 5.", Group: set.group})
		}
	}
	return f
}

// opens checks which event has the focus, and returns to the page.
func (r eventRun) opens(event string) {
	r.t.Helper()
	r.page(input.OK)
	r.expect("preview " + mainEntry.ID + " " + event)
	r.back(1)
}

func (r eventRun) keys(kinds ...input.Kind) {
	r.t.Helper()
	for _, kind := range kinds {
		r.press(input.Action{Kind: kind})
	}
}

func (r eventRun) ignored(actions ...input.Action) {
	r.t.Helper()
	for _, action := range actions {
		r.actions <- action
	}
	r.still()
}

func TestEventGroups(t *testing.T) {
	f := groupedExtras(4, 49, 4, 0)
	r := startEvents(t, f, f, false, true)
	r.opens("t0")
	r.keys(input.Right, input.Up)
	r.ignored(input.Action{Kind: input.Up, Repeat: true}, input.Action{Kind: input.Left}, input.Action{Kind: input.Right, Repeat: true})
	r.keys(input.Right, input.Down)
	r.opens("p0")
	r.keys(input.Right, input.Right, input.Up, input.Right)
	r.ignored(input.Action{Kind: input.Right}) // Eggs is the last tab
	r.keys(input.OK)
	r.ignored(input.Action{Kind: input.OK, Repeat: true}) // the same press
	r.opens("g0")
	r.ignored(input.Action{Kind: input.Left}, input.Action{Kind: input.Down})
	// Each group kept its place.
	r.keys(input.Up, input.Left, input.Down)
	r.opens("p2")
	r.keys(input.Up, input.Left, input.Down)
	r.opens("t1")
	r.back(1)
	r.finish()
}

func TestEventKeepsItsPlaceAfterAnApply(t *testing.T) {
	f := groupedExtras(4, 49, 4, 0)
	r := startEvents(t, f, f, false, true)
	r.keys(input.Right, input.Up, input.Right, input.Down, input.Right)
	r.page(input.OK)
	r.expect("preview " + mainEntry.ID + " p1")
	confirmable()
	r.actions <- input.Action{Kind: input.OK}
	r.frame()
	r.expect("apply " + mainEntry.ID + " p1 digest")
	r.ready()
	confirmable()
	r.page(input.OK) // Done
	r.opens("p1")
	r.keys(input.Up, input.Left, input.Down)
	r.opens("t1")
	r.back(1)
	r.finish()
}

// A held arrow passes all cards, shares pages and stops at both ends.
func TestEventHeldArrow(t *testing.T) {
	for name, held := range map[string]input.Action{
		"keyboard": {Repeat: true}, "TV remote": {Repeat: true, PossibleTap: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := groupedExtras(4, 49, 4, 0)
			r := startEvents(t, f, f, false, true)
			r.keys(input.Up, input.Right, input.Down)
			for _, end := range []struct {
				kind  input.Kind
				event string
			}{{input.Right, "p48"}, {input.Left, "p0"}} {
				held.Kind = end.kind
				r.actions <- input.Action{Kind: end.kind}
				for range 60 {
					r.actions <- held
				}
				waitFor(t, "the queue", func() bool { return len(r.actions) == 0 })
				r.quiet()
				for len(r.screen.fullFrames) > 0 {
					<-r.screen.fullFrames
				}
				r.opens(end.event)
			}
			r.back(1)
			r.finish()
		})
	}
}

func TestTVRemoteGoesFasterWhileHeld(t *testing.T) {
	f := groupedExtras(0, 49, 0, 0)
	page, err := testGames(t, f).events(mainEntry, nil)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	route := &catalogRoute{page: page}
	n := &catalogNavigation{replay: make(chan input.Action, 1)}
	presses := 0
	for action := (input.Action{Kind: input.Right}); route.focus < 48; action.Repeat, action.PossibleTap = true, true {
		if _, changed := n.moveEvent(route, action); !changed || presses > 49 {
			t.Fatal("stuck at", route.focus)
		}
		presses++
	}
	if presses > 27 {
		t.Error(presses, "repeats for 49 events")
	}
	before := route.focus
	if n.moveEvent(route, input.Action{Kind: input.Left}); route.focus != before-1 {
		t.Error("a new press moved to", route.focus)
	}
}

func TestEventTabsAndHeader(t *testing.T) {
	f := groupedExtras(2, 2, 0, 1)
	r := startEvents(t, f, f, false, true)
	r.keys(input.Up, input.Right)
	r.keys(input.Up) // the header
	r.ignored(input.Action{Kind: input.Right})
	r.keys(input.Down, input.Right, input.Down) // tabs, Other, row
	r.opens("o0")
	r.keys(input.Up, input.Up)
	r.actions <- input.Action{Kind: input.OK}
	r.left(true)
}

func TestEventsWithoutTabs(t *testing.T) {
	for name, f := range map[string]extrasFixture{"no group": groupedExtras(0, 0, 0, 3), "one group": groupedExtras(0, 3, 0, 0)} {
		t.Run(name, func(t *testing.T) {
			r := startEvents(t, f, f, false, true)
			r.actions <- input.Action{Kind: input.Up}
			r.still()
			r.actions <- input.Action{Kind: input.OK}
			r.left(true)
		})
	}
}

func TestEventResultNamesTheBox(t *testing.T) {
	if got := boxPlace.FindString("Place it in PC box 3, slot 12. Start the event save."); got != "PC box 3, slot 12" {
		t.Error(got)
	}
	if got := boxPlace.FindString("Adds a gift."); got != "" {
		t.Error(got)
	}
}

// The pace of a held arrow must not depend on how many repeats share a page.
func TestHeldArrowMovesTheSameInBatches(t *testing.T) {
	keys := []input.Action{{Kind: input.Right}}
	for range 7 {
		keys = append(keys, input.Action{Kind: input.Right, Repeat: true, PossibleTap: true})
	}
	for name, batched := range map[string]bool{"one by one": false, "batched": true} {
		t.Run(name, func(t *testing.T) {
			f := groupedExtras(0, 49, 0, 0)
			r := startEvents(t, f, f, false, true)
			if batched {
				// The rest waits in the queue once the first page is on screen.
				rest := func() {
					for _, key := range keys[1:] {
						r.actions <- key
					}
					r.actions <- input.Action{Kind: input.OK}
				}
				r.shown.shown.Store(&rest)
				r.actions <- keys[0]
			} else {
				for _, key := range keys {
					r.press(key)
				}
				r.actions <- input.Action{Kind: input.OK}
			}
			r.expect("preview " + mainEntry.ID + " p9")
		})
	}
}

// renamed answers a preview with another event than the list had.
type renamed struct{ extrasFixture }

func (f renamed) PreviewEvent(ctx context.Context, game, event string) (games.EventPreview, error) {
	preview, err := f.extrasFixture.PreviewEvent(ctx, game, event)
	preview.Title = "p1"
	return preview, err
}

func TestEventWithAnotherTitleCannotBeConfirmed(t *testing.T) {
	f := groupedExtras(1, 2, 0, 0)
	r := startEvents(t, renamed{f}, f, false, true)
	r.page(input.OK)
	r.expect("preview " + mainEntry.ID + " t0")
	confirmable()
	r.page(input.OK) // the only button loads the list again
	r.quiet()
	r.back(1)
	r.finish()
}

// changing gives a new list once the next event is applied.
type changing struct {
	extrasFixture
	gone    map[string]bool
	applied *atomic.Bool
}

func (f changing) Events(ctx context.Context, game string) (games.EventList, error) {
	list, err := f.extrasFixture.Events(ctx, game)
	if f.applied.Load() {
		var left []games.Event
		for _, event := range list.Events {
			if !f.gone[event.ID] {
				left = append(left, event)
			}
		}
		list.Events = left
	}
	return list, err
}

func (f changing) ApplyEvent(ctx context.Context, game, event, digest string) (string, error) {
	f.applied.Store(true)
	return f.extrasFixture.ApplyEvent(ctx, game, event, digest)
}

func TestReloadStaysInTheGroup(t *testing.T) {
	for name, tc := range map[string]struct {
		pokemon, right int
		gone           []string
		want           string
	}{
		"last of the group": {3, 2, []string{"p2"}, "p1"},
		"first":             {3, 0, []string{"p0"}, "p1"},
		"middle":            {3, 1, []string{"p1"}, "p2"},
		"others too":        {4, 2, []string{"t0", "p2", "p3"}, "p1"},
		"moved":             {3, 1, []string{"t0", "p0"}, "p1"},
		"empty group":       {1, 0, []string{"p0"}, "g0"},
	} {
		t.Run(name, func(t *testing.T) {
			f := groupedExtras(2, tc.pokemon, 2, 0)
			catalog := changing{f, map[string]bool{}, new(atomic.Bool)}
			for _, id := range tc.gone {
				catalog.gone[id] = true
			}
			r := startEvents(t, catalog, f, false, true)
			r.keys(input.Up, input.Right, input.Down)
			for range tc.right {
				r.keys(input.Right)
			}
			r.page(input.OK)
			event := fmt.Sprint("p", tc.right)
			r.expect("preview " + mainEntry.ID + " " + event)
			confirmable()
			r.actions <- input.Action{Kind: input.OK}
			r.frame()
			r.expect("apply " + mainEntry.ID + " " + event + " digest")
			r.ready()
			confirmable()
			r.page(input.OK) // Done
			r.opens(tc.want)
			r.back(1)
			r.finish()
		})
	}
}

// flaky fails the lists after an apply, as often as failures says.
type flaky struct {
	changing
	failures *atomic.Int32
}

func (f flaky) Events(ctx context.Context, game string) (games.EventList, error) {
	if f.applied.Load() && f.failures.Add(-1) >= 0 {
		return games.EventList{}, errors.New("no answer")
	}
	return f.changing.Events(ctx, game)
}

func TestRetryKeepsTheEvent(t *testing.T) {
	for want, gone := range map[string]map[string]bool{"p2": {}, "p1": {"p2": true}} {
		t.Run(want, func(t *testing.T) {
			f := groupedExtras(2, 3, 2, 0)
			catalog := flaky{changing{f, gone, new(atomic.Bool)}, new(atomic.Int32)}
			catalog.failures.Store(2)
			r := startEvents(t, catalog, f, false, true)
			r.keys(input.Up, input.Right, input.Down, input.Right, input.Right)
			r.page(input.OK)
			r.expect("preview " + mainEntry.ID + " p2")
			confirmable()
			r.actions <- input.Action{Kind: input.OK}
			r.frame()
			r.expect("apply " + mainEntry.ID + " p2 digest")
			r.ready()
			confirmable()
			r.page(input.OK) // Done
			r.page(input.OK) // Retry fails too
			r.page(input.OK)
			r.opens(want)
			r.back(1)
			r.finish()
		})
	}
}

// slow holds the list back until the test lets it go.
type slow struct {
	extrasFixture
	asked, list chan struct{}
}

func (f slow) Events(ctx context.Context, game string) (games.EventList, error) {
	select {
	case f.asked <- struct{}{}:
	default:
	}
	select {
	case <-f.list:
	case <-ctx.Done():
	}
	return f.extrasFixture.Events(ctx, game)
}

func TestHeaderBeforeTheListLeadsToTheTabs(t *testing.T) {
	f := groupedExtras(2, 3, 2, 0)
	catalog := slow{f, make(chan struct{}, 1), make(chan struct{})}
	r := beforeEvents(t, catalog, f, false, true)
	r.actions <- input.Action{Kind: input.OK}
	<-catalog.asked
	r.actions <- input.Action{Kind: input.Up}
	r.quiet()
	close(catalog.list)
	r.screen.waitForPage(t)
	r.keys(input.Down, input.Right, input.Down)
	r.opens("p0")
	r.back(1)
	r.finish()
}

// countingDisplay counts what the loop allocates from frame to frame.
type countingDisplay struct {
	display.Display
	full   chan struct{}
	frames atomic.Int32
	allocs atomic.Uint64
	before runtime.MemStats
}

func (d *countingDisplay) Present(_ *image.RGBA, regions ...image.Rectangle) error {
	if len(regions) == 1 && regions[0] == display.Bounds() {
		d.frames.Store(0)
		d.allocs.Store(0)
		d.full <- struct{}{}
		return nil
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	if d.frames.Add(1) > 1 {
		d.allocs.Add(after.Mallocs - d.before.Mallocs)
	}
	runtime.ReadMemStats(&d.before)
	return nil
}

func TestIdleEventsNeedNoMemory(t *testing.T) {
	for name, keys := range map[string][]input.Kind{"row": nil, "tabs": {input.Up}, "header": {input.Up, input.Up}} {
		t.Run(name, func(t *testing.T) {
			f := groupedExtras(4, 49, 4, 0)
			g := testGames(t, f)
			shown := &countingDisplay{full: make(chan struct{}, 10)}
			actions, done := make(chan input.Action, 5), make(chan error, 1)
			go func() {
				_, err := (catalogContext{display: shown, frame: image.NewRGBA(display.Bounds()), actions: actions,
					settings:      func(context.Context) (bool, error) { return false, nil },
					musicBackdrop: func() bool { return true }, allowBackdropMotion: func() bool { return true },
				}).run(t.Context(), "Games", g.events(mainEntry, nil))
				done <- err
			}()
			page := func() {
				select {
				case <-shown.full:
				case <-time.After(3 * time.Second):
					t.Fatal("missing page")
				}
			}
			page()
			page()
			for _, key := range keys {
				actions <- input.Action{Kind: key}
				page()
			}
			waitFor(t, "20 frames", func() bool { return shown.frames.Load() > 20 })
			// The waiting test itself and the clock need a little.
			t.Logf("%d allocations in %d frames", shown.allocs.Load(), shown.frames.Load()-1)
			if each := float64(shown.allocs.Load()) / float64(shown.frames.Load()-1); each >= 1 {
				t.Errorf("%.1f allocations per frame", each)
			}
			actions <- input.Action{Kind: input.Home}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}
