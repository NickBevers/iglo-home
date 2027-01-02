package app

import (
	"context"
	"fmt"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
)

type listDisplay struct {
	display.Display
	shown chan struct{}
}

func (d *listDisplay) Present(*image.RGBA, ...image.Rectangle) error {
	select {
	case d.shown <- struct{}{}:
	default:
	}
	return nil
}

func listScreen() *listDisplay { return &listDisplay{shown: make(chan struct{}, 100)} }

func await[T any](t *testing.T, signal <-chan T) T {
	t.Helper()
	select {
	case value := <-signal:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
		panic("unreachable")
	}
}

// card records its name and leaves the catalog.
func card(name string, opened chan string) catalogEntry {
	entry := command(name, func(context.Context, <-chan input.Action) error {
		opened <- name
		return errReturnHome
	})
	entry.key = name
	return entry
}

func TestFilmListOKFollowsTheTitleAcrossARefresh(t *testing.T) {
	screen, opened := listScreen(), make(chan string, 2)
	var loads atomic.Int32
	again := make(chan struct{})
	root := func(context.Context) (catalogPage, error) {
		page := catalogPage{title: "Movies", gallery: &filmgallery.Layout{},
			entries: []catalogEntry{card("A", opened), card("B", opened)}}
		switch loads.Add(1) {
		case 1:
			page.refresh = 200 * time.Millisecond
		case 2:
			page.entries[0], page.entries[1] = page.entries[1], page.entries[0]
			close(again)
		}
		return page, nil
	}
	actions := make(chan input.Action)
	done := runCatalog(t, screen, root, actions)
	await(t, screen.shown) // loading
	await(t, screen.shown)
	before := time.Now()
	await(t, again)
	await(t, screen.shown)
	actions <- input.Action{Kind: input.OK, At: before}
	actions <- input.Action{Kind: input.OK, At: time.Now().Add(time.Millisecond)}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if name := <-opened; name != "A" || len(opened) != 0 {
		t.Fatalf("opened %q, then %d more", name, len(opened))
	}
}

// pillList has three lists and Search above two lines of landscape cards.
func pillList(opened chan string, other ...catalogLoader) catalogLoader {
	return func(context.Context) (catalogPage, error) {
		page := catalogPage{title: "Films and series", gallery: &filmgallery.Layout{Navigation: 4, Pills: true, Cards: filmgallery.Landscape}}
		for i, name := range []string{"First", "Second", "Third", "Search"} {
			tab := link(name, "", nil)
			if i > 0 && i <= len(other) {
				tab.open, tab.tab = other[i-1], true
			}
			page.entries = append(page.entries, tab)
		}
		for i := range theme.FilmResumeColumns * 2 {
			page.entries = append(page.entries, card(fmt.Sprint("card ", i), opened))
		}
		return page, nil
	}
}

func TestTheShownListKeepsTheKeysWhileAnotherLoads(t *testing.T) {
	screen, opened := listScreen(), make(chan string, 1)
	started, cancelled := make(chan struct{}), make(chan struct{})
	slow := func(ctx context.Context) (catalogPage, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return catalogPage{}, ctx.Err()
	}
	third := make(chan struct{})
	quick := func(context.Context) (catalogPage, error) {
		defer close(third)
		page, err := pillList(opened)(context.Background())
		page.gallery.Active = 2
		page.entries[4] = card("third", opened)
		return page, err
	}
	actions := make(chan input.Action)
	done := runCatalog(t, screen, pillList(opened, slow, quick), actions)
	await(t, screen.shown)
	await(t, screen.shown)
	press := func(keys ...input.Kind) {
		for _, kind := range keys {
			actions <- input.Action{Kind: kind}
			time.Sleep(20 * time.Millisecond) // a press of its own
		}
	}
	press(input.Right, input.OK)
	await(t, started)
	press(input.Right, input.OK) // another pill takes its place
	await(t, cancelled)
	await(t, third)
	time.Sleep(100 * time.Millisecond)
	press(input.Down, input.OK)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if name := <-opened; name != "third" {
		t.Fatalf("opened %q", name)
	}
}

func TestBackLeadsFromAShelfToItsPillAndDownReturns(t *testing.T) {
	screen, opened := listScreen(), make(chan string, 1)
	actions := make(chan input.Action)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions,
			settings: func(context.Context) (bool, error) { return false, nil }}).run(ctx, filmsSection, pillList(opened))
		done <- err
	}()
	await(t, screen.shown)
	await(t, screen.shown)
	for _, kind := range []input.Kind{input.Down, input.Down, input.Back, input.Down, input.OK} {
		select {
		case actions <- input.Action{Kind: kind}:
		case err := <-done:
			t.Fatalf("left the list before %v: %v", kind, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if name, want := <-opened, fmt.Sprint("card ", theme.FilmResumeColumns); name != want {
		t.Fatalf("opened %q, want %q", name, want)
	}
}

func TestSceneTimerRestsWhileMotionIsBlocked(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var looks atomic.Int32
	_, err := (catalogContext{display: listScreen(), frame: image.NewRGBA(display.Bounds()), actions: make(chan input.Action),
		musicBackdrop:       func() bool { return true },
		allowBackdropMotion: func() bool { looks.Add(1); return false }}).run(ctx, filmsSection, pillList(make(chan string)))
	if err != nil {
		t.Fatal(err)
	}
	if got := looks.Load(); got > 4 {
		t.Fatalf("asked %d times in half a second", got)
	}
}
