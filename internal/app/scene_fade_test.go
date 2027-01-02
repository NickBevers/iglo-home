package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
)

// shownFrames keeps a copy of every frame that reaches the display.
type shownFrames struct {
	mu  sync.Mutex
	all [][]byte
}

func (f *shownFrames) add(frame *image.RGBA) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.all = append(f.all, slices.Clone(frame.Pix))
}

func (f *shownFrames) take() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := f.all
	f.all = nil
	return all
}

// fades counts the frames in which a pixel stands between the colour that it had
// and the colour that it gets. A change at once has none.
func fades(all [][]byte, at int) (steps int) {
	if len(all) < 3 {
		return 0
	}
	first, last := all[0][at:at+3], all[len(all)-1][at:at+3]
	for _, frame := range all[1 : len(all)-1] {
		if now := frame[at : at+3]; !bytes.Equal(now, first) && !bytes.Equal(now, last) {
			steps++
		}
	}
	return steps
}

// moved gives the pixel that changes most from the first frame to the last, in
// the sky on the right.
func moved(all [][]byte) (best int) {
	first, last, most := all[0], all[len(all)-1], 0
	for y := 200; y < 400; y += 7 {
		for x := 1100; x < 1900; x += 7 {
			at, sum := 4*(y*1920+x), 0
			for c := range 3 {
				sum += max(int(first[at+c])-int(last[at+c]), int(last[at+c])-int(first[at+c]))
			}
			if sum > most {
				best, most = at, sum
			}
		}
	}
	return best
}

// changeShown opens a page, presses the first keys and then Right, and gives the
// frames from that last key until the screen rests.
func changeShown(t *testing.T, root catalogLoader, animated, still bool, first ...input.Kind) [][]byte {
	t.Helper()
	shown := &shownFrames{}
	r := startCatalog(t, catalogContext{musicBackdrop: func() bool { return animated },
		allowBackdropMotion: func() bool { return !still }}, root, shown.add)
	r.screen.waitForPage(t)
	time.Sleep(200 * time.Millisecond)
	for _, kind := range first {
		r.actions <- input.Action{Kind: kind}
	}
	time.Sleep(time.Second)
	shown.take()
	r.actions <- input.Action{Kind: input.Right}
	time.Sleep(1500 * time.Millisecond)
	all := shown.take()
	return all
}

func consoleShelf(t *testing.T) catalogLoader {
	f := testShelf(9)
	g := testGames(t, f.extrasFixture)
	g.catalog = f
	return g.consoles
}

// filmShelf has two films with artwork of their own colours.
func filmShelf() catalogLoader {
	return func(context.Context) (catalogPage, error) {
		page := catalogPage{title: "All films", gallery: &filmgallery.Layout{}}
		for i, ink := range []color.RGBA{{R: 210, G: 60, A: 255}, {G: 90, B: 220, A: 255}, {G: 200, A: 255}} {
			entry := card(fmt.Sprint("film ", i), nil)
			entry.artID, entry.artStable, entry.artSize = fmt.Sprint("art", i), true, image.Pt(64, 64)
			entry.art = func(context.Context) (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(plainCover(ink))), nil
			}
			page.entries = append(page.entries, entry)
		}
		return page, nil
	}
}

type fadingPage struct {
	root  catalogLoader
	first []input.Kind
}

// fadingPages are a Games page, with its consoles below the recent games, and a
// film list.
func fadingPages(t *testing.T) map[string]fadingPage {
	return map[string]fadingPage{"games": {consoleShelf(t), []input.Kind{input.Down}}, "films": {root: filmShelf()}}
}

func TestSceneFadesThroughTheCatalogue(t *testing.T) {
	for name, page := range fadingPages(t) {
		all := changeShown(t, page.root, true, false, page.first...)
		if len(all) < 5 {
			t.Fatalf("%s: %d frames", name, len(all))
		}
		if steps := fades(all, moved(all)); steps < 3 {
			t.Errorf("%s: %d steps between the two scenes", name, steps)
		}
	}
}

func TestSceneDoesNotFadeWithoutMotion(t *testing.T) {
	for name, options := range map[string]struct{ animated, still bool }{"setting off": {false, false}, "dark screen": {true, true}} {
		for page, root := range map[string]catalogLoader{"films": filmShelf()} {
			all := changeShown(t, root, options.animated, options.still)
			if len(all) == 0 {
				t.Fatalf("%s, %s: no frames", name, page)
			}
			if steps := fades(all, moved(all)); steps > 0 {
				t.Errorf("%s, %s: %d steps between the two scenes", name, page, steps)
			}
		}
	}
}

// A screen that gets dark halfway shows the end of the fade, not half of it.
func TestBlockedMotionEndsTheFade(t *testing.T) {
	for name, page := range fadingPages(t) {
		var armed, blocked atomic.Bool
		var after, frames atomic.Int32
		var at, first int
		var start []byte
		shown := &shownFrames{}
		r := startCatalog(t, catalogContext{musicBackdrop: func() bool { return true },
			allowBackdropMotion: func() bool { return !blocked.Load() }}, page.root, func(frame *image.RGBA) {
			shown.add(frame)
			if blocked.Load() {
				after.Add(1)
				return
			}
			if !armed.Load() {
				return
			}
			// The first frames show the key. The block comes in the fade.
			if start == nil {
				start = slices.Clone(frame.Pix)
				return
			}
			moved := 0
			for y := 200; y < 400; y += 7 {
				for x := 1100; x < 1900; x += 7 {
					i := 4 * (y*frame.Stride/4 + x)
					moved += max(int(frame.Pix[i])-int(start[i]), int(start[i])-int(frame.Pix[i]))
				}
			}
			if at, first = moved, int(frames.Add(1)); at > 400 && first > 3 {
				blocked.Store(true)
			}
		})
		r.screen.waitForPage(t)
		time.Sleep(200 * time.Millisecond)
		for _, kind := range page.first {
			r.actions <- input.Action{Kind: kind}
		}
		time.Sleep(time.Second)
		armed.Store(true)
		r.actions <- input.Action{Kind: input.Right}
		time.Sleep(700 * time.Millisecond)
		if !blocked.Load() {
			t.Fatalf("%s: no fade to block", name)
		}
		if after.Load() == 0 {
			t.Errorf("%s: a half faded picture stays on the screen", name)
		}
	}
}
