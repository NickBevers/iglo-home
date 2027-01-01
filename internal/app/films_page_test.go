package app

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/video"
)

const lateness = 500 * time.Millisecond

// lateDisplay shows each frame well after it was given.
type lateDisplay struct {
	display.Display
	shown atomic.Int64
}

func (d *lateDisplay) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	d.shown.Store(time.Now().Add(lateness).UnixNano())
	return d.Display.Present(frame, regions...)
}

func (d *lateDisplay) Shown() time.Time { return time.Unix(0, d.shown.Load()) }

// loaded closes the channel when the page of the loader is there.
func loaded(root catalogLoader) (catalogLoader, <-chan struct{}) {
	done := make(chan struct{})
	first := sync.OnceFunc(func() { close(done) })
	return func(ctx context.Context) (catalogPage, error) {
		defer first()
		return root(ctx)
	}, done
}

func TestFilmIgnoresOKFromBeforeThePageWasShown(t *testing.T) {
	film := video.Item{ID: "film", Title: "The Forest", Kind: video.Film}
	client := &detailCatalog{items: map[string]video.Item{film.ID: film}}
	for _, session := range []string{"one", "two"} {
		client.sessions = append(client.sessions, &fakePlayback{session: session, log: &reportLog{}})
	}
	nothing := func(context.Context, func(mpv.Event)) error { return nil }
	player := &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{nothing, nothing}}
	screen := &lateDisplay{Display: imagedisplay.New()}
	root, ready := loaded(newFilms(FilmsOptions{Player: player}).detail(client, film, nil, 0))
	actions := make(chan input.Action)
	done := runCatalog(t, screen, root, actions)
	<-ready
	time.Sleep(lateness / 5)
	actions <- input.Action{Kind: input.OK, At: time.Now()} // the TV has not shown Play yet
	time.Sleep(2 * lateness)
	actions <- input.Action{Kind: input.OK, At: time.Now()}
	actions <- input.Action{Kind: input.Home}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(player.requests) != 1 {
		t.Fatalf("played %d times", len(player.requests))
	}
}

type switchingCatalog struct {
	seriesCatalog
	cancelled chan struct{}
}

func (c *switchingCatalog) Episodes(ctx context.Context, _, season, _ string, _ int) (video.Page, error) {
	if season == "second" {
		<-ctx.Done()
		close(c.cancelled)
		return video.Page{}, ctx.Err()
	}
	return video.Page{Items: c.episodes}, nil
}

func TestArrowsWaitDuringASeasonSwitch(t *testing.T) {
	series := video.Item{ID: "show", Kind: video.Series, Title: "The Show", Overview: "About."}
	client := &switchingCatalog{cancelled: make(chan struct{})}
	client.seasons = []video.Item{{ID: "first", Title: "Season 1"}, {ID: "second", Title: "Season 2"}}
	client.episodes = []video.Item{{ID: "e1", Kind: video.Episode, Title: "One", Episode: 1}}
	root, ready := loaded(newFilms(FilmsOptions{}).series(client, series))
	actions := make(chan input.Action)
	done := runCatalog(t, imagedisplay.New(), root, actions)
	<-ready
	time.Sleep(100 * time.Millisecond)
	for _, kind := range []input.Kind{input.Down, input.Right, input.OK, input.Left, input.Up, input.Left, input.Left} {
		actions <- input.Action{Kind: kind}
	}
	select {
	case <-client.cancelled:
		t.Fatal("an arrow left the season that loads")
	case <-time.After(200 * time.Millisecond):
	}
	actions <- input.Action{Kind: input.Back}
	select {
	case <-client.cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("Back did not work")
	}
	actions <- input.Action{Kind: input.Home}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// The shelf asks for a small copy of a backdrop. The page must not take it.
func TestFilmBackdropIsFetchedForItsOwnPageAndFadedAside(t *testing.T) {
	var small bytes.Buffer
	if err := jpeg.Encode(&small, image.NewRGBA(image.Rect(0, 0, 640, 360)), nil); err != nil {
		t.Fatal(err)
	}
	var fetched atomic.Int32
	open := func(context.Context) (io.ReadCloser, error) {
		fetched.Add(1)
		return io.NopCloser(bytes.NewReader(small.Bytes())), nil
	}
	item := video.Item{ID: "film", Backdrop: "r1", HasBackdrop: true}
	cache := artwork.New(catalogArtBudget)
	shelf := detailArtwork(nil, item, video.Backdrop, item.Backdrop, image.Pt(640, 360))
	shelf.art = open
	load := func(art *catalogArt, route *catalogRoute, id string) {
		t.Helper()
		art.sync(t.Context(), route)
		if art.ready != nil {
			if art.thumbs[id] != nil {
				t.Fatal("the picture was made in the input loop")
			}
			for result := range art.ready {
				art.receive(result, route)
			}
		}
	}
	art := &catalogArt{cache: cache}
	load(art, &catalogRoute{page: catalogPage{entries: []catalogEntry{shelf}}}, shelf.artID)
	full := backdropArtwork(nil, item, filmpage.Veil{From: theme.FilmDetailVeilFrom, End: theme.FilmDetailVeilEnd})
	full.art = open
	page := &catalogRoute{page: catalogPage{detail: &filmdetail.State{}, detailArt: [2]catalogEntry{{}, full}, entries: []catalogEntry{{}}}}
	load(art, page, full.artID)
	picture := art.thumbs[full.artID]
	if fetched.Load() != 2 || picture == nil || picture.Bounds().Dx() != theme.Width || picture.Bounds().Dy() != theme.FilmDetailVeilEnd {
		t.Fatalf("fetched %d times, picture %v", fetched.Load(), picture)
	}
	// It stays while a page of the same title loads again.
	art.reset()
	art.sync(t.Context(), page)
	if art.thumbs[full.artID] != picture || art.ready != nil {
		t.Fatal("the picture was lost")
	}
}

func TestSeriesCardsTellLengthOrPosition(t *testing.T) {
	entries := []catalogEntry{{}, {}}
	updateSeriesRows(entries, []video.Item{
		{Kind: video.Episode, Episode: 4, Duration: 50 * time.Minute, Resume: time.Minute},
		{Kind: video.Episode, Episode: 5, Resume: 12*time.Minute + 5*time.Second},
	})
	if first, second := entries[0].row, entries[1].row; first.Detail != "Episode 4 · 50 min" || first.Summary != "49 min left" ||
		second.Detail != "Episode 5" || second.Summary != "Stopped at 12:05" {
		t.Fatalf("rows %+v and %+v", first, second)
	}
}

// seriesRoute is a series page with its seasons, two buttons and its episodes.
func seriesRoute(seasons, episodes int) *catalogRoute {
	page := catalogPage{title: "The Show", gallery: &filmgallery.Layout{Navigation: seasons, TabsOnly: true,
		Series: &filmgallery.Series{ActionCount: 2}}}
	for i := range seasons + 2 + episodes {
		page.entries = append(page.entries, catalogEntry{row: browser.Row{Title: "Item"}, sight: strconv.Itoa(i)})
	}
	return &catalogRoute{page: page}
}

func TestSightKeepsWhatAReloadKeeps(t *testing.T) {
	start := time.Now()
	ok := input.Action{Kind: input.OK}
	detail := func(actions ...string) catalogPage {
		page := catalogPage{title: "Film", detail: &filmdetail.State{}}
		for _, action := range actions {
			page.entries = append(page.entries, catalogEntry{row: browser.Row{Title: action}, sight: "film"})
		}
		return page
	}
	route := &catalogRoute{page: detail("Resume", "From the start")}
	var seen sight
	seen.see(1, route, start)
	pressed := start.Add(time.Second)
	route.page = detail("Resume", "From the start") // loaded again
	seen.see(1, route, start.Add(2*time.Second))
	if seen.early(route, ok, pressed, headerNone, time.Time{}) {
		t.Fatal("an OK on a button that stayed was dropped")
	}
	route.page = detail("From the start") // it moved to the front
	seen.see(1, route, start.Add(2500*time.Millisecond))
	if seen.early(route, ok, pressed, headerNone, time.Time{}) {
		t.Fatal("an OK on a button that moved was dropped")
	}
	route.page = detail("Play")
	seen.see(1, route, start.Add(3*time.Second))
	if !seen.early(route, ok, pressed, headerNone, time.Time{}) {
		t.Fatal("an OK counted for a button that was not there")
	}
}

func TestSightDoesNotCountWhatIsOffScreen(t *testing.T) {
	start := time.Now()
	pressed := start.Add(time.Second)
	for _, c := range []struct {
		name          string
		before, after int
	}{{"episode", 8 + 2 + 4, 8 + 2 + 5}, {"season", 4, 5}} {
		route := seriesRoute(8, 9)
		route.focus = c.before
		var seen sight
		seen.see(1, route, start)
		// The arrow is handled and OK is read before the TV shows the move.
		seen.early(route, input.Action{Kind: input.Right}, pressed, headerNone, time.Time{})
		route.focus = c.after
		route.page.gallery.FollowNav(c.after)
		seen.see(1, route, start.Add(2*time.Second))
		if !seen.early(route, input.Action{Kind: input.OK}, pressed, headerNone, time.Time{}) {
			t.Fatalf("OK opened a %s that was not seen", c.name)
		}
	}
}

// The answer can be read before an arrow that was pressed while it loaded, or
// after it. TestArrowsWaitDuringASeasonSwitch has the arrow first.
func TestArrowFromBeforeTheSeasonWasShownDoesNothing(t *testing.T) {
	start := time.Now()
	route := seriesRoute(2, 3)
	var seen sight
	seen.see(1, route, start)
	for _, kind := range []input.Kind{input.Down, input.Up, input.Left, input.Right} {
		if !seen.early(route, input.Action{Kind: kind}, start.Add(-time.Second), headerNone, time.Time{}) {
			t.Fatalf("%v from before the page moved on it", kind)
		}
		if seen.early(route, input.Action{Kind: kind}, start.Add(time.Second), headerNone, time.Time{}) {
			t.Fatalf("%v on the page was dropped", kind)
		}
	}
	if seen.early(route, input.Action{Kind: input.Back}, start.Add(-time.Second), headerNone, time.Time{}) {
		t.Fatal("Back was dropped")
	}
}

func TestBackdropGoesWithItsPage(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 1, 1))
	art := &catalogArt{cache: artwork.New(catalogArtBudget), backdropID: "a", backdrop: picture}
	art.sync(t.Context(), &catalogRoute{page: catalogPage{title: "Season 2"}})
	if art.backdrop != picture {
		t.Fatal("a season that loads lost the picture")
	}
	series := seriesRoute(1, 0)
	series.page.filmSeriesBackdrop.artID = "a"
	art.sync(t.Context(), series)
	if art.backdrop != picture {
		t.Fatal("the same backdrop was dropped")
	}
	art.sync(t.Context(), seriesRoute(1, 0)) // a series without one
	if art.backdrop != nil {
		t.Fatal("the picture of another page stayed")
	}
}

// fallbackFake is both services: a file that will not play, and its match.
type fallbackFake struct {
	detailCatalog
	video.Provider
	match video.Item
}

func (f *fallbackFake) CheckPlayable(context.Context, string, string) error {
	return video.ErrUnplayable
}
func (f *fallbackFake) WatchMarker(string) func(context.Context) error { return nil }
func (f *fallbackFake) Catalog(context.Context) (video.Catalog, error) { return f, nil }
func (f *fallbackFake) Match(context.Context, video.Item, video.Item) (video.Item, error) {
	return f.match, nil
}

func TestFilmFallbackWithoutALengthShowsWhereItStopped(t *testing.T) {
	film := video.Item{ID: "film", Title: "The Forest", Kind: video.Film, Duration: time.Hour}
	fake := &fallbackFake{match: video.Item{ID: "other", Resume: 12*time.Minute + 5*time.Second}}
	fake.items = map[string]video.Item{film.ID: film}
	page, err := newFilms(FilmsOptions{Fallback: &FilmsFallback{Provider: fake}}).detail(fake, film, nil, 0)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if page.detail.Progress != 0 || page.detail.Left != "Stopped at 12:05" {
		t.Fatalf("progress %v, %q", page.detail.Progress, page.detail.Left)
	}
}

// After playback the page loads again. An OK on the button that stayed on
// screen counts, also when the answer is read first.
func TestFilmKeepsOKOverItsReload(t *testing.T) {
	film := video.Item{ID: "film", Title: "The Forest", Kind: video.Film}
	client := &detailCatalog{items: map[string]video.Item{film.ID: film}}
	for _, session := range []string{"one", "two"} {
		client.sessions = append(client.sessions, &fakePlayback{session: session, log: &reportLog{}})
	}
	nothing := func(context.Context, func(mpv.Event)) error { return nil }
	player := &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{nothing, nothing}}
	detail := newFilms(FilmsOptions{Player: player}).detail(client, film, nil, 0)
	loads, answer := make(chan struct{}, 4), make(chan struct{}, 4)
	var count atomic.Int32
	root := func(ctx context.Context) (catalogPage, error) {
		if count.Add(1) == 2 {
			loads <- struct{}{}
			<-answer
		}
		page, err := detail(ctx)
		if count.Load() == 1 {
			loads <- struct{}{}
		}
		return page, err
	}
	actions := make(chan input.Action)
	done := runCatalog(t, imagedisplay.New(), root, actions)
	<-loads
	time.Sleep(100 * time.Millisecond)
	actions <- input.Action{Kind: input.OK}
	<-loads // the page after playback is on screen and loads
	time.Sleep(100 * time.Millisecond)
	pressed := time.Now()
	answer <- struct{}{}
	time.Sleep(200 * time.Millisecond)
	actions <- input.Action{Kind: input.OK, At: pressed}
	actions <- input.Action{Kind: input.Home}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(player.requests) != 2 {
		t.Fatalf("played %d times", len(player.requests))
	}
}
