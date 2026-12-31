package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/video"
)

// fakeProvider pairs like Iglo Video when poll is set, and signs in like
// Jellyfin Quick Connect when it is not.
type fakeProvider struct {
	mu       sync.Mutex
	poll     time.Duration
	begun    int
	checks   int
	approved bool
	paired   bool
	revoked  bool
	expired  bool
	retry    time.Duration
	// block holds FinishSignIn until it is closed.
	block chan struct{}
}

type retryError struct{ after time.Duration }

func (e retryError) Error() string             { return "Wait before trying again." }
func (e retryError) RetryAfter() time.Duration { return e.after }

func (p *fakeProvider) Name() string { return "Fake" }

func (p *fakeProvider) Catalog(context.Context) (video.Catalog, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.paired {
		return nil, video.ErrSignedOut
	}
	return fakeCatalog{p}, nil
}

func (p *fakeProvider) BeginSignIn(context.Context) (video.SignIn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.begun++
	return video.SignIn{
		Code: fmt.Sprintf("12345%d", p.begun), PollAfter: p.poll, Expires: time.Now().Add(5 * time.Minute),
		Title: "Pair", Notice: "Approve the code.", Waiting: "Not yet.",
	}, nil
}

func (p *fakeProvider) FinishSignIn(context.Context, video.SignIn) (bool, error) {
	p.mu.Lock()
	block := p.block
	p.mu.Unlock()
	if block != nil {
		<-block
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.checks++
	if p.expired {
		p.expired = false
		return false, video.ErrSignedOut
	}
	if p.retry > 0 {
		retry := p.retry
		p.retry = 0
		return false, retryError{retry}
	}
	if p.approved {
		p.paired, p.revoked = true, false
	}
	return p.approved, nil
}

type fakeCatalog struct{ p *fakeProvider }

func (c fakeCatalog) Libraries(context.Context) ([]video.Library, error) {
	return []video.Library{{ID: "lb_1", Name: "Movies"}}, nil
}

func (c fakeCatalog) ContinueWatching(_ context.Context, cursor string, _ int) (video.Page, error) {
	if cursor == "cu_2" {
		return video.Page{Items: []video.Item{{ID: "it_2", Kind: video.Film, Title: "Second"}}}, nil
	}
	return video.Page{Items: []video.Item{{ID: "it_1", Kind: video.Film, Title: "A Light Below", Resume: 13 * time.Minute}}, Next: "cu_2"}, nil
}

func (c fakeCatalog) NextUp(context.Context, string, int) (video.Page, error) {
	return video.Page{Scanning: true}, nil
}

func (c fakeCatalog) RecentlyAdded(context.Context, string, string, int) (video.Page, error) {
	return video.Page{}, nil
}

func (c fakeCatalog) Browse(_ context.Context, _, cursor string, _ int) (video.Page, error) {
	if cursor == "" {
		return video.Page{Items: []video.Item{{ID: "it_1", Kind: video.Film, Title: "One"}}, Next: "cu_2"}, nil
	}
	return video.Page{Items: []video.Item{{ID: "it_2", Kind: video.Film, Title: "Two"}}}, nil
}

func (c fakeCatalog) Search(context.Context, string, string, int) (video.Page, error) {
	return video.Page{}, nil
}

func (c fakeCatalog) Seasons(context.Context, string) (video.Page, error) { return video.Page{}, nil }

func (c fakeCatalog) Episodes(context.Context, string, string, string, int) (video.Page, error) {
	return video.Page{}, nil
}

func (c fakeCatalog) Item(context.Context, string) (video.Item, error) { return video.Item{}, nil }

func (c fakeCatalog) Artwork(context.Context, video.Item, video.ArtKind, int, int) (io.ReadCloser, error) {
	return nil, errors.New("no art")
}

func (c fakeCatalog) LibraryKeys(context.Context, string) ([]string, error) { return nil, nil }

func (c fakeCatalog) Prepare(context.Context, string, video.Languages) (video.Playback, error) {
	return nil, errors.New("no playback")
}

type fakeClock struct{ now time.Time }

func (c *fakeClock) time() time.Time             { return c.now }
func (c *fakeClock) advance(after time.Duration) { c.now = c.now.Add(after) }

func TestPairingPollsUntilApproved(t *testing.T) {
	provider := &fakeProvider{poll: 2 * time.Second}
	clock := &fakeClock{now: time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)}
	screen := newFilms(FilmsOptions{Provider: provider})
	screen.now = clock.time
	ctx := context.Background()
	page, err := screen.root(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if page.title != "Pair" || page.refresh != 2*time.Second || page.pairing == nil || page.pairing.Code != "123451" {
		t.Fatalf("pairing page %+v", page)
	}
	// A refresh before poll_after_seconds does not poll.
	screen.root(ctx)
	if provider.checks != 0 {
		t.Fatalf("polled %d times before the wait", provider.checks)
	}
	clock.advance(2 * time.Second)
	page, _ = screen.root(ctx)
	if provider.begun != 1 || provider.checks != 1 || page.pairing == nil || page.pairing.Code != "123451" {
		t.Fatalf("refresh started %d codes and made %d checks", provider.begun, provider.checks)
	}
	// A manual check right after the refresh waits too.
	if err := page.entries[0].run(ctx, nil); err == nil || err.Error() != "Not yet." || provider.checks != 1 {
		t.Fatalf("manual check = %v after %d checks", err, provider.checks)
	}
	// Get a new code forgets the old one.
	if err := page.entries[1].run(ctx, nil); err != nil {
		t.Fatal(err)
	}
	page, _ = screen.root(ctx)
	if provider.begun != 2 || page.pairing == nil || page.pairing.Code != "123452" {
		t.Fatalf("new code: begun %d, %+v", provider.begun, page.entries[0].row)
	}
	// An expired challenge starts a new one by itself.
	clock.advance(2 * time.Second)
	provider.expired = true
	page, _ = screen.root(ctx)
	if provider.begun != 3 || page.pairing == nil || page.pairing.Code != "123453" {
		t.Fatalf("after expiry: begun %d, %+v", provider.begun, page.entries[0].row)
	}
	clock.advance(2 * time.Second)
	provider.approved = true
	page, err = screen.root(ctx)
	if err != nil || page.title != "Films and series" {
		t.Fatalf("after approval %+v, %v", page, err)
	}
	if page.refresh != 0 || len(page.entries) != 6 || page.entries[page.initialFocus].row.Title != "A Light Below" {
		t.Fatalf("library page %+v", page)
	}
}

func TestPairingHonoursRetryAfterAndOnePoll(t *testing.T) {
	provider := &fakeProvider{poll: 2 * time.Second}
	clock := &fakeClock{now: time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)}
	screen := newFilms(FilmsOptions{Provider: provider})
	screen.now = clock.time
	ctx := context.Background()
	screen.root(ctx)
	clock.advance(2 * time.Second)
	provider.retry = 30 * time.Second
	page, _ := screen.root(ctx)
	if provider.checks != 1 || page.refresh != 30*time.Second {
		t.Fatalf("after rate limit: %d checks, refresh %s", provider.checks, page.refresh)
	}
	clock.advance(10 * time.Second)
	if err := page.entries[0].run(ctx, nil); err == nil || provider.checks != 1 {
		t.Fatalf("manual check inside Retry-After = %v, %d checks", err, provider.checks)
	}
	clock.advance(20 * time.Second)
	// A slow poll is the only one in flight.
	block := make(chan struct{})
	provider.mu.Lock()
	provider.block = block
	provider.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		screen.root(ctx)
	}()
	waitFor(t, "the slow poll", func() bool {
		screen.mu.Lock()
		defer screen.mu.Unlock()
		return screen.polling
	})
	if err := page.entries[0].run(ctx, nil); err == nil {
		t.Fatal("a second poll ran while one was in flight")
	}
	close(block)
	<-done
	if provider.checks != 2 {
		t.Fatalf("made %d checks", provider.checks)
	}
}

func TestQuickConnectStillChecksByHand(t *testing.T) {
	provider := &fakeProvider{}
	screen := newFilms(FilmsOptions{Provider: provider})
	ctx := context.Background()
	page, _ := screen.root(ctx)
	if page.refresh != 0 || !page.entries[1].reload || page.entries[1].row.Title != "Get a new code" {
		t.Fatalf("sign in page %+v", page)
	}
	if err := page.entries[0].run(ctx, nil); err == nil || err.Error() != "Not yet." {
		t.Fatalf("check before approval = %v", err)
	}
	screen.root(ctx)
	if provider.begun != 2 {
		t.Fatalf("each load starts a new Quick Connect code, got %d", provider.begun)
	}
	provider.approved = true
	if err := page.entries[0].run(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if page, _ := screen.root(ctx); page.title != "Films and series" {
		t.Fatalf("after approval %+v", page)
	}
}

func TestHomeRowsFollowTheCursor(t *testing.T) {
	provider := &fakeProvider{paired: true}
	screen := newFilms(FilmsOptions{Provider: provider})
	ctx := context.Background()
	root, err := screen.root(ctx)
	if err != nil {
		t.Fatal(err)
	}
	page, err := root.entries[0].open(ctx)
	if err != nil || page.initialFocus != 0 {
		t.Fatalf("continue watching category should keep focus on its pill, got %d: %v", page.initialFocus, err)
	}
	last := len(page.entries) - 1
	if err != nil || page.entries[last].row.Title != "More" || page.entries[last-1].row.Title != "A Light Below" {
		t.Fatalf("continue watching %+v, %v", page, err)
	}
	next, err := page.entries[last].open(ctx)
	if err != nil || next.entries[len(next.entries)-1].row.Title != "Second" || next.gallery.Navigation != last-1 {
		t.Fatalf("second page %+v, %v", next, err)
	}
}

func TestCursorMoreAndScanning(t *testing.T) {
	provider := &fakeProvider{paired: true}
	screen := newFilms(FilmsOptions{Provider: provider})
	ctx := context.Background()
	catalog, _ := provider.Catalog(ctx)
	page, err := screen.list(catalog, "Movies", "", "", func(ctx context.Context, cursor string) (video.Page, error) {
		return catalog.Browse(ctx, "lb_1", cursor, 1)
	})(ctx)
	if err != nil || len(page.entries) != 2 || page.entries[1].row.Title != "More" {
		t.Fatalf("first page %+v, %v", page, err)
	}
	next, err := page.entries[1].open(ctx)
	if err != nil || len(next.entries) != 1 || next.entries[0].row.Title != "Two" {
		t.Fatalf("second page %+v, %v", next, err)
	}
	scanning, _ := screen.collection(catalog, "Next up", "", func(ctx context.Context) (video.Page, error) {
		return catalog.NextUp(ctx, "", 10)
	})(ctx)
	if scanning.refresh != scanRefresh || scanning.notice == "" {
		t.Fatalf("scanning page %+v", scanning)
	}
}

// runCatalog runs the catalogue on the image display until it returns.
func runCatalog(t *testing.T, screen display.Display, root catalogLoader, actions chan input.Action) <-chan error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions}).run(ctx, "Films and series", root)
		done <- err
	}()
	return done
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second) // a busy Mac draws slowly
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

type catalogPaintDisplay struct {
	*imagedisplay.Display
	fullFrames chan struct{}
}

func (d *catalogPaintDisplay) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	if err := d.Display.Present(frame, regions...); err != nil {
		return err
	}
	if len(regions) == 1 && regions[0] == display.Bounds() {
		d.fullFrames <- struct{}{}
	}
	return nil
}

func (d *catalogPaintDisplay) waitForPage(t *testing.T) {
	t.Helper()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	// A route paints its loading state and then the page with its rows.
	for range 2 {
		select {
		case <-d.fullFrames:
		case <-timeout.C:
			t.Fatal("timed out waiting for the catalogue page")
		}
	}
}

func TestSignedOutDropsTheRouteStack(t *testing.T) {
	for _, from := range []string{"open", "play"} {
		t.Run(from, func(t *testing.T) {
			var roots atomic.Int32
			var signedOut atomic.Bool
			child := func(context.Context) (catalogPage, error) {
				return catalogPage{}, video.ErrSignedOut
			}
			root := func(context.Context) (catalogPage, error) {
				roots.Add(1)
				if signedOut.Load() {
					return catalogPage{title: "Pair", entries: []catalogEntry{{row: browser.Row{Title: "Check approval"}, reload: true}}}, nil
				}
				entry := link("Movies", "", func(context.Context) (catalogPage, error) {
					return catalogPage{title: "Movies", entries: []catalogEntry{
						link("Deeper", "", child),
						{
							row: browser.Row{Title: "Play"},
							play: func(context.Context, <-chan input.Action, image.Image) error {
								signedOut.Store(true)
								return video.ErrSignedOut
							},
						},
					}}, nil
				})
				return catalogPage{title: "Films and series", entries: []catalogEntry{entry}}, nil
			}
			actions := make(chan input.Action, 4)
			screen := &catalogPaintDisplay{
				Display:    imagedisplay.New(),
				fullFrames: make(chan struct{}, 8),
			}
			done := runCatalog(t, screen, root, actions)
			screen.waitForPage(t)
			actions <- input.Action{Kind: input.OK}
			screen.waitForPage(t)
			if from == "open" {
				signedOut.Store(true)
			} else {
				actions <- input.Action{Kind: input.Down}
			}
			actions <- input.Action{Kind: input.OK}
			waitFor(t, "the root again", func() bool { return roots.Load() == 2 })
			// One Back leaves the section: no route of the old sign in is left.
			actions <- input.Action{Kind: input.Back}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Back did not leave the section, so older routes were kept")
			}
		})
	}
}

func TestRefreshKeepsRowsWhileUnavailable(t *testing.T) {
	var loads, opened atomic.Int32
	root := func(context.Context) (catalogPage, error) {
		if loads.Add(1) > 1 {
			return catalogPage{}, fmt.Errorf("%w: share missing", video.ErrUnavailable)
		}
		return catalogPage{title: "Next up", refresh: 10 * time.Millisecond, entries: []catalogEntry{
			link("Row", "", func(context.Context) (catalogPage, error) {
				opened.Add(1)
				return catalogPage{title: "Row"}, nil
			}),
		}}, nil
	}
	actions := make(chan input.Action, 2)
	done := runCatalog(t, imagedisplay.New(), root, actions)
	waitFor(t, "failed refreshes", func() bool { return loads.Load() >= 4 })
	actions <- input.Action{Kind: input.OK}
	waitFor(t, "the kept row to open", func() bool { return opened.Load() == 1 })
	close(actions)
	<-done
}

// fakePlayer plays like mpv: it loads, then runs one script step per play.
type fakePlayer struct {
	mu       sync.Mutex
	requests []mpv.Request
	script   []func(ctx context.Context, notify func(mpv.Event)) error
}

func (p *fakePlayer) Play(ctx context.Context, request mpv.Request, _ <-chan input.Action, notify func(mpv.Event)) error {
	p.mu.Lock()
	p.requests = append(p.requests, request)
	step := p.script[len(p.requests)-1]
	p.mu.Unlock()
	notify(mpv.Event{Kind: mpv.PlaybackStarted})
	// Let the start go out at the start offset.
	time.Sleep(20 * time.Millisecond)
	return step(ctx, notify)
}

func at(seconds float64) mpv.Event {
	data, _ := json.Marshal(seconds)
	return mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos", Data: data}
}

func paused(value bool) mpv.Event {
	data, _ := json.Marshal(value)
	return mpv.Event{Kind: mpv.PropertyChanged, Property: "pause", Data: data}
}

type reportLog struct {
	mu      sync.Mutex
	reports []string
}

func (l *reportLog) add(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reports = append(l.reports, line)
}

func (l *reportLog) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.reports...)
}

// fakePlayback starts its interval at start, like an episode in a shared
// file, and records every report.
type fakePlayback struct {
	session string
	start   time.Duration
	log     *reportLog
	check   error
	refuse  video.ReportKind
}

func (p *fakePlayback) Request(offset time.Duration) mpv.Request {
	return mpv.Request{Source: "https://192.0.2.1/" + p.session, Start: p.start + offset, From: p.start}
}

func (p *fakePlayback) Report(_ context.Context, report video.Report) error {
	line := fmt.Sprintf("%s %s %s", p.session, report.Kind, p.Logical(report.Position))
	if report.Paused {
		line += " paused"
	}
	if report.Outcome != "" {
		line += " " + string(report.Outcome)
	}
	p.log.add(line)
	if report.Kind == p.refuse {
		return fmt.Errorf("%w: superseded", video.ErrSessionClosed)
	}
	return nil
}

func (p *fakePlayback) Logical(position time.Duration) time.Duration { return position - p.start }

func (p *fakePlayback) Check(context.Context) error { return p.check }

type playbackCatalog struct {
	fakeCatalog
	sessions []*fakePlayback
	prepared int
}

func (c *playbackCatalog) Prepare(context.Context, string, video.Languages) (video.Playback, error) {
	next := c.sessions[c.prepared]
	c.prepared++
	return next, nil
}

func equalLines(t *testing.T, got, want []string) {
	t.Helper()
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Fatalf("reports\n got %q\nwant %q", got, want)
	}
}

func TestPlaybackReopensAfterTheSessionCloses(t *testing.T) {
	log := &reportLog{}
	start := 24 * time.Minute
	catalog := &playbackCatalog{sessions: []*fakePlayback{
		// The first stream fails, and HEAD says media_changed.
		{session: "ps_1", start: start, log: log, check: fmt.Errorf("%w: media changed", video.ErrSessionClosed)},
		// The second session is superseded by another device on pause.
		{session: "ps_2", start: start, log: log, refuse: video.Pause},
		{session: "ps_3", start: start, log: log},
	}}
	player := &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{
		func(_ context.Context, notify func(mpv.Event)) error {
			notify(at(start.Seconds() + 300))
			return errors.New("mpv could not play the media")
		},
		func(ctx context.Context, notify func(mpv.Event)) error {
			notify(at(start.Seconds() + 310))
			notify(paused(true))
			<-ctx.Done()
			return ctx.Err()
		},
		func(_ context.Context, notify func(mpv.Event)) error {
			notify(at(start.Seconds() + 320))
			notify(mpv.Event{Kind: mpv.EndFile, Reason: "stop"})
			return nil
		},
	}}
	screen := newFilms(FilmsOptions{Provider: &fakeProvider{paired: true}, Player: player})
	if err := screen.play(context.Background(), catalog, video.Item{ID: "it_1", Title: "Kite Observatory"}, time.Minute, nil, nil); err != nil {
		t.Fatal(err)
	}
	var starts []time.Duration
	for _, request := range player.requests {
		starts = append(starts, request.Start-start)
	}
	if fmt.Sprint(starts) != fmt.Sprint([]time.Duration{time.Minute, 5 * time.Minute, 5*time.Minute + 10*time.Second}) {
		t.Fatalf("reopened at %v", starts)
	}
	equalLines(t, log.lines(), []string{
		"ps_1 start 1m0s",
		"ps_2 start 5m0s",
		"ps_2 pause 5m10s paused",
		"ps_3 start 5m10s",
		"ps_3 stop 5m20s stopped",
	})
}

func TestSeekIsSentBeforeLaterReports(t *testing.T) {
	log := &reportLog{}
	reports := newPlayReport(&fakePlayback{session: "ps_1", log: log}, 0, nil)
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan bool, 1)
	go func() { started <- reports.run(ctx, time.Hour) }()
	reports.observe(mpv.Event{Kind: mpv.PlaybackStarted})
	waitFor(t, "start", func() bool { return len(log.lines()) == 1 })
	reports.observe(at(10))
	// mpv moves time-pos before the seek lands. No sample may go out then,
	// and a pause during the seek waits for it.
	reports.observe(mpv.Event{Kind: mpv.Seek})
	reports.observe(at(600))
	reports.sample()
	reports.observe(paused(true))
	reports.observe(mpv.Event{Kind: mpv.SeekLanded})
	reports.observe(at(601))
	reports.observe(paused(false))
	reports.sample()
	waitFor(t, "the seek", func() bool { return len(log.lines()) == 5 })
	// A seek still in flight at the end is sent as landed before the stop,
	// and reaching the end by that seek is not the natural end.
	reports.observe(mpv.Event{Kind: mpv.Seek})
	reports.observe(at(900))
	reports.observe(mpv.Event{Kind: mpv.EndFile, Reason: "eof"})
	cancel()
	<-started
	reports.finish(context.Background(), false)
	equalLines(t, log.lines(), []string{
		"ps_1 start 0s",
		"ps_1 seek 10m0s paused",
		"ps_1 pause 10m0s paused",
		"ps_1 resume 10m1s",
		"ps_1 progress 10m1s",
		"ps_1 seek 15m0s",
		"ps_1 stop 15m0s stopped",
	})
}

func TestNaturalEndAfterPlayback(t *testing.T) {
	log := &reportLog{}
	reports := newPlayReport(&fakePlayback{session: "ps_1", log: log}, 0, nil)
	reports.observe(mpv.Event{Kind: mpv.PlaybackStarted})
	reports.observe(mpv.Event{Kind: mpv.Seek})
	reports.observe(mpv.Event{Kind: mpv.SeekLanded})
	reports.observe(at(100))
	reports.observe(at(130))
	reports.observe(mpv.Event{Kind: mpv.EndFile, Reason: "eof"})
	reports.finish(context.Background(), false)
	equalLines(t, log.lines(), []string{"ps_1 seek 1m40s", "ps_1 stop 2m10s ended"})
}

func TestSearchHidesGroupsWithoutMatches(t *testing.T) {
	edit := catalogEntry{row: browser.Row{Title: "Edit query"}}
	first := catalogEntry{row: browser.Row{Title: "First episode", Kind: "Episode"}}
	film := catalogEntry{row: browser.Row{Title: "A film", Kind: "Film"}}
	second := catalogEntry{row: browser.Row{Title: "Second episode", Kind: "Episode"}}
	entries, groups := groupSearchEntries(edit, []catalogEntry{first, film, second})
	if len(entries) != 4 || entries[0].row != edit.row || entries[1].row != film.row ||
		entries[2].row != first.row || entries[3].row != second.row {
		t.Fatalf("unexpected result order %+v", entries)
	}
	if len(groups) != 2 || groups[0].Title != "Movies" || groups[0].Start != 1 || groups[0].End != 2 ||
		groups[1].Title != "Episodes" || groups[1].Start != 2 || groups[1].End != 4 {
		t.Fatalf("unexpected result groups %+v", groups)
	}
}

type emptyFilmCatalog struct {
	fakeCatalog
}

func (c emptyFilmCatalog) Browse(context.Context, string, string, int) (video.Page, error) {
	return video.Page{}, nil
}

func TestEmptyFilmSectionsUseTheirOwnCard(t *testing.T) {
	provider := &fakeProvider{paired: true}
	screen := newFilms(FilmsOptions{Provider: provider})
	routes := filmRoutes{films: screen, client: emptyFilmCatalog{fakeCatalog{provider}}}
	movies, err := routes.library(video.Library{Name: "Movies", Kind: video.FilmLibrary}, 0, "")(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if movies.gallery.Empty == nil || movies.gallery.Empty.Title != "No movies yet" ||
		movies.gallery.Empty.Status != "Fake connected" || len(movies.entries) != movies.gallery.Navigation {
		t.Fatalf("unexpected empty Movies page %+v", movies)
	}
	search, err := routes.searchResults("Zebra", "")(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if search.gallery.Empty == nil || search.gallery.Empty.Title != "No matching titles" ||
		len(search.entries) != 1 || !search.entries[0].back || search.entries[0].row.Title != "Edit search query" {
		t.Fatalf("unexpected empty search page %+v", search)
	}
}
