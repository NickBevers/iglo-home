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
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/video"
)

// A fade that begins while the shelf scrolls would keep it half shifted.
func TestSceneFadeWaitsForTheScroll(t *testing.T) {
	columns := (&filmgallery.Layout{}).Columns()
	inks := []color.RGBA{{R: 210, G: 60, A: 255}, {G: 90, B: 220, A: 255}, {G: 200, A: 255}}
	root := func(context.Context) (catalogPage, error) {
		page := catalogPage{title: "All films", gallery: &filmgallery.Layout{}}
		for i := range 4 * columns {
			ink := inks[i/columns%2] // the third line has the colours of the first
			entry := card(fmt.Sprint("film ", i), nil)
			entry.artID, entry.artStable, entry.artSize = fmt.Sprint("art", i), true, image.Pt(64, 64)
			entry.art = func(context.Context) (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(plainCover(ink))), nil
			}
			page.entries = append(page.entries, entry)
		}
		return page, nil
	}
	var mu sync.Mutex
	var pressed time.Time
	var before []byte
	var waited time.Duration
	r := startCatalog(t, catalogContext{musicBackdrop: func() bool { return true }}, root, func(frame *image.RGBA) {
		mu.Lock()
		defer mu.Unlock()
		if pressed.IsZero() {
			before = append(before[:0], frame.Pix...)
			return
		}
		changed := 0
		for y := 200; y < 400; y += 7 {
			for x := 1100; x < 1900; x += 7 {
				i := frame.PixOffset(x, y)
				if !bytes.Equal(frame.Pix[i:i+3], before[i:i+3]) {
					changed++
				}
			}
		}
		if waited == 0 && changed > 10 {
			waited = time.Since(pressed)
		}
	})
	r.screen.waitForPage(t)
	time.Sleep(200 * time.Millisecond)
	r.actions <- input.Action{Kind: input.Down}
	time.Sleep(time.Second)
	mu.Lock()
	pressed = time.Now()
	mu.Unlock()
	r.actions <- input.Action{Kind: input.Down}
	time.Sleep(time.Second)
	mu.Lock()
	defer mu.Unlock()
	t.Log("waited", waited)
	if waited < theme.FilmScrollDuration {
		t.Errorf("the background changed after %v, during the scroll", waited)
	}
}

// lateBackdrop is a series whose backdrop comes when it is let through, and
// whose second season never does.
type lateBackdrop struct {
	switchingCatalog
	let  chan struct{}
	file []byte
}

func (c *lateBackdrop) Artwork(ctx context.Context, _ video.Item, kind video.ArtKind, _, _ int) (io.ReadCloser, error) {
	if kind != video.Backdrop {
		return nil, fmt.Errorf("no %s", kind)
	}
	select {
	case <-c.let:
		return io.NopCloser(bytes.NewReader(c.file)), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestSeasonSwitchEndsTheFade(t *testing.T) {
	client := &lateBackdrop{let: make(chan struct{}), file: plainCover(color.RGBA{R: 40, G: 200, B: 240, A: 255})}
	client.cancelled = make(chan struct{})
	client.seasons = []video.Item{{ID: "first", Title: "Season 1"}, {ID: "second", Title: "Season 2"}}
	client.episodes = []video.Item{{ID: "e1", Kind: video.Episode, Title: "One", Episode: 1}}
	root, ready := loaded(newFilms(FilmsOptions{}).series(client, video.Item{ID: "show", Kind: video.Series, Title: "The Show", HasBackdrop: true}))
	var mu sync.Mutex
	var last []byte
	r := startCatalog(t, catalogContext{musicBackdrop: func() bool { return true }}, root, func(frame *image.RGBA) {
		mu.Lock()
		defer mu.Unlock()
		last = slices.Clone(frame.Pix)
	})
	await(t, ready)
	for _, kind := range []input.Kind{input.Down, input.Right} {
		time.Sleep(300 * time.Millisecond)
		r.actions <- input.Action{Kind: kind}
	}
	time.Sleep(time.Second)
	// A place where only the backdrop is.
	at := func() color.RGBA {
		mu.Lock()
		defer mu.Unlock()
		i := 4 * (300*1920 + 1700)
		return color.RGBA{last[i], last[i+1], last[i+2], last[i+3]}
	}
	before := at()
	close(client.let)
	// The fade has begun when that place is well on its way.
	for deadline := time.Now().Add(3 * time.Second); max(int(at().B)-int(before.B), int(before.B)-int(at().B)) < 12; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no fade")
		}
	}
	r.actions <- input.Action{Kind: input.OK}
	time.Sleep(time.Second)
	art, _, err := image.Decode(bytes.NewReader(client.file))
	if err != nil {
		t.Fatal(err)
	}
	want := filmpage.Fade(context.Background(), art, filmpage.Veil{From: theme.FilmVeilFrom, End: theme.FilmVeilEnd}).RGBAAt(1700, 300)
	if got := at(); got != want {
		t.Errorf("the screen rests on %v, the backdrop is %v", got, want)
	}
}
