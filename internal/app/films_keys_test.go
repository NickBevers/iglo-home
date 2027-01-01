package app

import (
	"context"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/video"
)

const pause = 150 * time.Millisecond

// press sends a key that was pressed now, and gives the page time to show.
func press(actions chan input.Action, kind input.Kind) {
	actions <- input.Action{Kind: kind, At: time.Now()}
	time.Sleep(pause)
}

func leave(t *testing.T, actions chan input.Action, done <-chan error) {
	t.Helper()
	actions <- input.Action{Kind: input.Home}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// filmSearch runs the page and returns once it takes letters.
func filmSearch(t *testing.T, root catalogLoader, actions chan input.Action) <-chan error {
	t.Helper()
	screen := listScreen()
	done := runCatalog(t, screen, root, actions)
	await(t, screen.shown) // loading
	await(t, screen.shown)
	return done
}

// slowSearch has one match and More, and holds each answer until it is let go.
func slowSearch(opened chan string) (catalogLoader, chan struct{}, chan struct{}) {
	asked, answer := make(chan struct{}, 5), make(chan struct{})
	match := func(name string) catalogEntry {
		entry := card(name, opened)
		entry.row.Kind = "Film"
		return entry
	}
	load := func(page catalogPage) catalogLoader {
		return func(ctx context.Context) (catalogPage, error) {
			asked <- struct{}{}
			select {
			case <-answer:
			case <-ctx.Done():
			}
			return page, ctx.Err()
		}
	}
	root := searchPage(func(string) catalogLoader {
		next := load(catalogPage{entries: []catalogEntry{match("new")}})
		return load(catalogPage{entries: []catalogEntry{match("first"),
			{searchMore: true, row: browser.Row{Title: "More"}, open: next}}})
	})
	return root, asked, answer
}

func TestSearchLetterAlwaysCounts(t *testing.T) {
	asked := make(chan string, 5)
	root := searchPage(func(query string) catalogLoader {
		return func(context.Context) (catalogPage, error) {
			asked <- query
			return catalogPage{}, nil
		}
	})
	actions := make(chan input.Action, 8)
	done := filmSearch(t, root, actions)
	actions <- input.Action{Kind: input.OK, At: time.Now().Add(-time.Hour)}
	assertReceived(t, asked, "A")
	leave(t, actions, done)
}

func TestSearchMatchesStayClosedAfterAMoveAway(t *testing.T) {
	opened := make(chan string, 5)
	root, asked, answer := slowSearch(opened)
	actions := make(chan input.Action, 8)
	done := filmSearch(t, root, actions)
	actions <- input.Action{Kind: input.Text, Text: "a"}
	await(t, asked)
	press(actions, input.OK)   // Search
	press(actions, input.Left) // Delete
	await(t, asked)
	answer <- struct{}{}
	time.Sleep(pause)
	press(actions, input.OK)
	leave(t, actions, done)
	if len(opened) != 0 {
		t.Fatalf("opened %q", <-opened)
	}
}

func TestSearchOKFromBeforeTheMatchesDoesNothing(t *testing.T) {
	for _, more := range []bool{false, true} {
		opened := make(chan string, 5)
		root, asked, answer := slowSearch(opened)
		actions := make(chan input.Action, 8)
		done := filmSearch(t, root, actions)
		actions <- input.Action{Kind: input.Text, Text: "a"}
		await(t, asked)
		press(actions, input.OK) // Search asks again and goes to the matches
		await(t, asked)
		if more {
			answer <- struct{}{}
			time.Sleep(pause)
			press(actions, input.Down) // More
			press(actions, input.OK)
			await(t, asked)
		}
		before := time.Now()
		answer <- struct{}{}
		time.Sleep(pause)
		actions <- input.Action{Kind: input.OK, At: before}
		time.Sleep(pause)
		if len(opened) != 0 {
			t.Fatalf("more %v: an OK from before opened %q", more, <-opened)
		}
		actions <- input.Action{Kind: input.OK, At: time.Now()}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if name, want := <-opened, map[bool]string{false: "first", true: "new"}[more]; name != want {
			t.Fatalf("opened %q, want %q", name, want)
		}
	}
}

func TestArrowFromBeforeTheMatchesStaysOnThem(t *testing.T) {
	opened := make(chan string, 5)
	root, asked, answer := slowSearch(opened)
	actions := make(chan input.Action, 8)
	done := filmSearch(t, root, actions)
	actions <- input.Action{Kind: input.Text, Text: "a"}
	await(t, asked)
	press(actions, input.OK) // Search asks again and goes to the matches
	await(t, asked)
	before := time.Now()
	answer <- struct{}{}
	time.Sleep(pause)
	actions <- input.Action{Kind: input.Up, At: before}
	actions <- input.Action{Kind: input.OK, At: time.Now()}
	select {
	case name := <-opened:
		if name != "first" {
			t.Fatalf("opened %q", name)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the old arrow left the matches")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRightWithoutMatchesStillCounts(t *testing.T) {
	now := time.Now()
	s := sight{screen: gameScreen{film: true}, since: map[thing]time.Time{}, layout: now, typing: true}
	r := &catalogRoute{search: &catalogSearch{key: 8}} // I, at the right edge
	if s.early(r, input.Action{Kind: input.Right}, now.Add(-time.Second), headerNone, time.Time{}) {
		t.Fatal("Right was dropped while the matches are on their way")
	}
	r.page.entries = make([]catalogEntry, 1)
	if !s.early(r, input.Action{Kind: input.Right}, now.Add(-time.Second), headerNone, time.Time{}) {
		t.Fatal("an old Right went to new matches")
	}
}

// A finished episode: Resume and From the start become Play, so Right then leads
// to the next episode.
func TestArrowFromBeforeAReloadDoesNotPickAnotherButton(t *testing.T) {
	for _, answerFirst := range []bool{true, false} {
		opened := make(chan string, 5)
		var loads atomic.Int32
		answer := make(chan struct{})
		root := func(context.Context) (catalogPage, error) {
			names := []string{"Resume", "From the start", "Next episode"}
			page := catalogPage{title: "Episode", detail: &filmdetail.State{}}
			if loads.Add(1) == 1 {
				page.refresh = 3 * pause
			} else {
				<-answer
				names = []string{"Play", "Next episode"}
			}
			for i, name := range names {
				entry := card(name, opened)
				entry.sight = "episode"
				page.entries = append(page.entries, entry)
				kind := filmdetail.Play
				if i == len(names)-1 {
					kind = filmdetail.NextEpisode
				}
				page.detail.Actions = append(page.detail.Actions, filmdetail.Action{Label: name, Kind: kind})
			}
			return page, nil
		}
		actions := make(chan input.Action, 8)
		done := runCatalog(t, imagedisplay.New(), root, actions)
		time.Sleep(pause)
		before := time.Now()
		if !answerFirst {
			actions <- input.Action{Kind: input.Right, At: before}
		}
		waitFor(t, "the reload", func() bool { return loads.Load() == 2 })
		answer <- struct{}{}
		time.Sleep(pause)
		if answerFirst {
			actions <- input.Action{Kind: input.Right, At: before}
		}
		actions <- input.Action{Kind: input.OK, At: before}
		time.Sleep(pause)
		if len(opened) != 0 {
			t.Fatalf("answer first %v: opened %q", answerFirst, <-opened)
		}
		leave(t, actions, done)
	}
}

// The viewer chose the second pill and then moved to the third.
func TestAnotherPillStopsTheOneThatLoads(t *testing.T) {
	screen, opened := listScreen(), make(chan string, 1)
	started, answer := make(chan struct{}), make(chan struct{})
	slow := func(ctx context.Context) (catalogPage, error) {
		close(started)
		select {
		case <-answer:
		case <-ctx.Done():
		}
		return catalogPage{title: "Second", gallery: &filmgallery.Layout{}}, ctx.Err()
	}
	third := func(context.Context) (catalogPage, error) {
		opened <- "third"
		return catalogPage{}, nil
	}
	actions := make(chan input.Action, 8)
	done := runCatalog(t, screen, pillList(opened, slow, third), actions)
	time.Sleep(2 * pause)
	press(actions, input.Right)
	press(actions, input.OK)
	await(t, started)
	press(actions, input.Right)
	close(answer)
	time.Sleep(pause)
	press(actions, input.OK)
	leave(t, actions, done)
	if len(opened) != 1 {
		t.Fatal("the third list was not asked for")
	}
}

// Right and OK at once, on a card and on a pill that are completely on screen.
func TestQuickOKOnAVisibleCardCounts(t *testing.T) {
	for _, onCard := range []bool{true, false} {
		opened := make(chan string, 2)
		second := func(context.Context) (catalogPage, error) {
			opened <- "Second"
			return catalogPage{}, nil
		}
		screen := &lateDisplay{Display: imagedisplay.New()}
		actions := make(chan input.Action, 8)
		done := runCatalog(t, screen, pillList(opened, second), actions)
		time.Sleep(lateness + 2*pause)
		want := "Second"
		if onCard {
			want = "card 1"
			actions <- input.Action{Kind: input.Down, At: time.Now()}
			time.Sleep(lateness + pause)
		}
		pressed := time.Now()
		actions <- input.Action{Kind: input.Right, At: pressed}
		actions <- input.Action{Kind: input.OK, At: pressed}
		select {
		case name := <-opened:
			if name != want {
				t.Fatalf("opened %q, want %q", name, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("OK on %q was dropped", want)
		}
		if onCard {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		} else {
			leave(t, actions, done)
		}
	}
}

// presentCount counts the frames that reach the TV.
type presentCount struct {
	display.Display
	frames atomic.Int32
}

func (d *presentCount) Present(*image.RGBA, ...image.Rectangle) error {
	d.frames.Add(1)
	return nil
}

func showSeries() (catalogLoader, <-chan struct{}) {
	client := &switchingCatalog{cancelled: make(chan struct{})}
	client.seasons = []video.Item{{ID: "first", Title: "Season 1"}, {ID: "second", Title: "Season 2"}}
	client.episodes = []video.Item{{ID: "e1", Kind: video.Episode, Title: "One", Episode: 1}}
	return loaded(newFilms(FilmsOptions{}).series(client, video.Item{ID: "show", Kind: video.Series, Title: "The Show"}))
}

func TestNothingMovesOverASeriesWhileASeasonLoads(t *testing.T) {
	root, ready := showSeries()
	screen := &presentCount{Display: imagedisplay.New()}
	actions := make(chan input.Action, 8)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions,
			musicBackdrop: func() bool { return true }}).run(ctx, filmsSection, root)
		done <- err
	}()
	await(t, ready)
	for _, kind := range []input.Kind{input.Down, input.Right, input.OK} {
		time.Sleep(3 * pause) // a race test draws slowly
		press(actions, kind)
	}
	time.Sleep(time.Second) // what the keys themselves draw
	before := screen.frames.Load()
	time.Sleep(4 * pause)
	if drawn := screen.frames.Load() - before; drawn != 0 {
		t.Fatalf("drew %d frames over the old season", drawn)
	}
	leave(t, actions, done)
}

func TestSeriesSceneTimerRestsWhileMotionIsBlocked(t *testing.T) {
	root, _ := showSeries()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var looks atomic.Int32
	_, err := (catalogContext{display: listScreen(), frame: image.NewRGBA(display.Bounds()), actions: make(chan input.Action),
		musicBackdrop:       func() bool { return true },
		allowBackdropMotion: func() bool { looks.Add(1); return false }}).run(ctx, filmsSection, root)
	if err != nil {
		t.Fatal(err)
	}
	if got := looks.Load(); got > 4 {
		t.Fatalf("asked %d times in half a second", got)
	}
}

func TestWholeHoursHaveNoMinutes(t *testing.T) {
	for length, want := range map[time.Duration]string{59 * time.Minute: "59 min", time.Hour: "1 h", 150 * time.Minute: "2 h 30 min"} {
		if got := runningTime(length); got != want {
			t.Errorf("%q, want %q", got, want)
		}
		if got := hours(length); got != want {
			t.Errorf("%q, want %q", got, want)
		}
		if got := dashboardLeft(length, "min"); got != want+" left" {
			t.Errorf("%q, want %q", got, want+" left")
		}
	}
}
