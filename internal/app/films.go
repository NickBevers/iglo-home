package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/playback/loading"
	"github.com/NickBevers/iglo-home/internal/video"
)

// VideoPlayer plays one request. *mpv.Player is the real one.
type VideoPlayer interface {
	Play(ctx context.Context, request mpv.Request, actions <-chan input.Action, notify func(mpv.Event)) error
}

type FilmsOptions struct {
	Provider         video.Provider
	Fallback         *FilmsFallback
	Player           VideoPlayer
	AudioLanguage    string
	SubtitleLanguage string
	LibraryLanguages map[string]video.Languages
}

type films struct {
	FilmsOptions
	mu       sync.Mutex
	pending  *video.SignIn
	polling  bool
	nextPoll time.Time
	now      func() time.Time
}

func newFilms(opts FilmsOptions) *films { return &films{FilmsOptions: opts} }

const filmPageSize = 40

// scanRefresh reloads a list while the service scans, so new rows appear.
const scanRefresh = 15 * time.Second

func link(title, detail string, open catalogLoader) catalogEntry {
	return catalogEntry{row: browser.Row{Title: title, Detail: detail}, open: open}
}

func command(title string, run catalogAction) catalogEntry {
	return catalogEntry{row: browser.Row{Title: title}, run: run}
}

func (f *films) root(ctx context.Context) (catalogPage, error) {
	client, err := f.Provider.Catalog(ctx)
	if errors.Is(err, video.ErrSignedOut) {
		return f.signIn(ctx)
	}
	if err != nil {
		return catalogPage{}, err
	}
	libraries, err := client.Libraries(ctx)
	if errors.Is(err, video.ErrSignedOut) {
		return f.signIn(ctx)
	}
	if err != nil {
		return catalogPage{}, err
	}
	return (filmRoutes{films: f, client: client, libraries: libraries}).landing(ctx), nil
}

// signIn shows the code to approve. A provider that polls by itself keeps
// one code and checks it on every refresh of this page.
func (f *films) signIn(ctx context.Context) (catalogPage, error) {
	f.mu.Lock()
	pending := f.pending
	f.mu.Unlock()
	var notice string
	refresh := time.Duration(0)
	// The service says when a code expired. The TV clock may be off, so
	// it does not decide that itself.
	if pending != nil {
		done, wait, err := f.check(ctx, pending)
		if done {
			f.forget(pending)
			return f.root(ctx)
		}
		refresh = wait
		if errors.Is(err, video.ErrSignedOut) {
			f.forget(pending)
			pending = nil
		} else if err != nil {
			notice = err.Error()
		}
	}
	if pending == nil {
		connection, err := f.Provider.BeginSignIn(ctx)
		if err != nil {
			return catalogPage{}, err
		}
		pending = &connection
		refresh = connection.PollAfter
		if connection.PollAfter > 0 {
			f.mu.Lock()
			f.pending = pending
			f.nextPoll = f.clock().Add(connection.PollAfter)
			f.mu.Unlock()
		}
	}
	connection := *pending
	if notice == "" {
		notice = connection.Notice
	}
	page := catalogPage{title: connection.Title, notice: notice}
	if connection.PollAfter > 0 {
		page.refresh = max(refresh, connection.PollAfter)
	}
	check := command("Check approval", func(ctx context.Context, _ <-chan input.Action) error {
		approved, _, err := f.check(ctx, &connection)
		if err != nil {
			return err
		}
		if !approved {
			return errors.New(connection.Waiting)
		}
		f.forget(pending)
		return nil
	})
	check.row.Detail = "Code " + connection.Code
	again := catalogEntry{row: browser.Row{Title: "Get a new code"}, reload: true}
	if connection.PollAfter > 0 {
		again = command("Get a new code", func(context.Context, <-chan input.Action) error {
			f.forget(pending)
			return nil
		})
	}
	page.entries = []catalogEntry{check, again}
	return page, nil
}

// check polls the code once. Only one poll runs at a time, and the next
// waits for poll_after_seconds or a longer Retry-After. A skipped check
// returns not approved and how long to wait.
func (f *films) check(ctx context.Context, signIn *video.SignIn) (bool, time.Duration, error) {
	f.mu.Lock()
	now := f.clock()
	if f.polling || now.Before(f.nextPoll) {
		wait := max(f.nextPoll.Sub(now), signIn.PollAfter)
		f.mu.Unlock()
		return false, wait, nil
	}
	f.polling = true
	f.mu.Unlock()
	done, err := f.Provider.FinishSignIn(ctx, *signIn)
	wait := signIn.PollAfter
	var retry video.RetryAfter
	if errors.As(err, &retry) {
		wait = max(wait, retry.RetryAfter())
	}
	f.mu.Lock()
	f.polling = false
	f.nextPoll = f.clock().Add(wait)
	f.mu.Unlock()
	return done, wait, err
}

func (f *films) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}

func (f *films) forget(signIn *video.SignIn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pending == signIn {
		f.pending = nil
	}
}

func searchPage(search func(string) catalogLoader) catalogLoader {
	return func(context.Context) (catalogPage, error) {
		return catalogPage{title: "Search", notice: "Enter a title using the remote, keyboard or phone.", search: search}, nil
	}
}

func (f *films) collection(client video.Catalog, title, series string, fetch func(context.Context) (video.Page, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		items, err := fetch(ctx)
		return f.items(client, title, series, items), err
	}
}

// list shows one page and a More row that follows the provider's cursor.
func (f *films) list(client video.Catalog, title, series, cursor string, fetch func(context.Context, string) (video.Page, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := fetch(ctx, cursor)
		if err != nil {
			return catalogPage{}, err
		}
		page := f.items(client, title, series, result)
		if result.Next != "" && len(result.Items) > 0 {
			page.entries = append(page.entries, link("More", "", f.list(client, title, series, result.Next, fetch)))
		}
		return page, nil
	}
}

func (f *films) episodes(client video.Catalog, series, season, title string) catalogLoader {
	return f.list(client, title, series, "", func(ctx context.Context, cursor string) (video.Page, error) {
		return client.Episodes(ctx, series, season, cursor, filmPageSize)
	})
}

func (f *films) items(client video.Catalog, title, series string, items video.Page) catalogPage {
	page := catalogPage{title: title, gallery: &filmgallery.Layout{Shelf: title}}
	for _, item := range items.Items {
		var open catalogLoader
		detail := ""
		switch item.Kind {
		case video.Series:
			detail = "Series"
			open = f.collection(client, item.Title, item.ID, func(ctx context.Context) (video.Page, error) {
				return client.Seasons(ctx, item.ID)
			})
		case video.Season:
			open = f.episodes(client, series, item.ID, item.Title)
		case video.Film, video.Episode:
			open = f.detail(client, item)
			if item.SeriesTitle != "" {
				detail = fmt.Sprintf("%s · S%d E%d", item.SeriesTitle, item.Season, item.Episode)
			} else if item.Year > 0 {
				detail = fmt.Sprint(item.Year)
			}
			if item.Watched {
				detail = strings.TrimPrefix(detail+" · Watched", " · ")
			}
		default:
			continue
		}
		entry := link(item.Title, detail, open)
		entry.row.Summary = item.Overview
		if item.Resume >= time.Second && !item.Watched {
			entry.row.Summary = "Resume at " + item.Resume.Truncate(time.Second).String()
			if item.Overview != "" {
				entry.row.Summary += "  ·  " + item.Overview
			}
		}
		entry.row.Watched = item.Watched
		if item.Duration > 0 && item.Resume > 0 && !entry.row.Watched {
			entry.row.Progress = min(1, float64(item.Resume)/float64(item.Duration))
		}
		if item.Resume >= time.Second && !entry.row.Watched {
			if item.Kind == video.Episode && item.Episode > 0 {
				entry.row.Detail = fmt.Sprintf("S%d E%d · Resume at %s", item.Season, item.Episode, dashboardTime(item.Resume))
			} else {
				entry.row.Detail = "Resume at " + dashboardTime(item.Resume)
			}
		}
		page.entries = append(page.entries, filmArt(client, item, entry))
	}
	if len(page.entries) == 0 {
		page.notice = "Nothing to show here yet."
	}
	if items.Scanning {
		page.notice = "Scanning the library. New titles appear when the scan is done."
		page.refresh = scanRefresh
	}
	return page
}

func filmArt(client video.Catalog, item video.Item, entry catalogEntry) catalogEntry {
	if item.Art != "" {
		entry.artID = item.ID + ":" + item.Art
		if item.Kind == video.Episode {
			entry.artSize = image.Pt(theme.BrowserPosterWidth, theme.BrowserEpisodeHeight)
		}
		size := mediaArtSize(entry)
		entry.art = func(ctx context.Context) (io.ReadCloser, error) {
			return client.Artwork(ctx, item, video.Primary, size.X, size.Y)
		}
	}
	return entry
}

func (f *films) detail(client video.Catalog, previous video.Item) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		item, err := client.Item(ctx, previous.ID)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: item.Title}
		start := item.Resume
		var fallback *fallbackTitle
		source, canFallback := client.(fallbackSource)
		if f.Fallback != nil && canFallback {
			// Probe only on the detail screen. Play asks for a fresh verdict
			// because the file or the unstarted session may have changed.
			if err := source.CheckPlayable(ctx, item.ID, item.Revision); errors.Is(err, video.ErrUnplayable) {
				fallback = f.findFallback(ctx, source, item)
				if fallback == nil {
					page.notice = err.Error()
				}
			} else if errors.Is(err, video.ErrSignedOut) {
				return catalogPage{}, err
			}
		}
		var hint string
		if fallback != nil {
			start = fallback.item.Resume
			hint = "Plays through Jellyfin"
		}
		add := func(label string, resume bool) {
			entry := catalogEntry{
				row: browser.Row{Title: label, Summary: item.Overview, Detail: hint},
				play: func(ctx context.Context, actions <-chan input.Action, art image.Image) error {
					var offset time.Duration
					if resume && item.Resume >= time.Second {
						offset = item.Resume
					}
					err := f.play(ctx, client, item, offset, art, actions)
					if f.Fallback == nil || !canFallback || !errors.Is(err, video.ErrUnplayable) {
						return err
					}
					target := fallback
					if target == nil {
						target = f.findFallback(ctx, source, item)
					}
					if target == nil {
						return err
					}
					return f.playFallback(ctx, source, item, target, resume, art, actions)
				},
			}
			page.entries = append(page.entries, filmArt(client, item, entry))
		}
		if start >= time.Second {
			add("Resume at "+start.Truncate(time.Second).String(), true)
			add("Play from the beginning", false)
		} else {
			add("Play", false)
		}
		return page, nil
	}
}

// maxReopen bounds how often one play reopens after the service closed
// its session or replaced its file.
const maxReopen = 3

func (f *films) play(ctx context.Context, client video.Catalog, item video.Item, offset time.Duration, art image.Image, actions <-chan input.Action) error {
	if f.Player == nil {
		return errors.New("Video playback is unavailable.")
	}
	languages := video.Languages{Audio: f.AudioLanguage, Subtitles: f.SubtitleLanguage}
	languages, err := playbackLanguages(ctx, client, item.ID, languages, f.LibraryLanguages)
	if err != nil {
		return err
	}
	return f.playTitle(ctx, item, offset, art, actions, false, func(ctx context.Context) (video.Playback, error) {
		return client.Prepare(ctx, item.ID, languages)
	})
}

func playbackLanguages(ctx context.Context, client video.Catalog, id string, defaults video.Languages, libraries map[string]video.Languages) (video.Languages, error) {
	if len(libraries) == 0 {
		return defaults, nil
	}
	keys, err := client.LibraryKeys(ctx, id)
	if err != nil {
		return video.Languages{}, err
	}
	for _, key := range keys {
		if preference, ok := libraries[strings.ToLower(key)]; ok {
			return preference, nil
		}
	}
	return defaults, nil
}

func (f *films) playTitle(ctx context.Context, item video.Item, offset time.Duration, art image.Image, actions <-chan input.Action, stopUnstarted bool, prepare func(context.Context) (video.Playback, error)) error {
	if f.Player == nil {
		return errors.New("Video playback is unavailable.")
	}
	for attempt := 0; ; attempt++ {
		playback, err := prepare(ctx)
		if err != nil {
			return err
		}
		details := loading.Details{Title: item.Title, Series: item.SeriesTitle, Season: item.Season,
			Episode: item.Episode, Resume: offset, Artwork: art}
		next, err := f.playOnce(ctx, playback, offset, details, actions, stopUnstarted)
		if !errors.Is(err, video.ErrSessionClosed) {
			return err
		}
		if attempt == maxReopen {
			return errors.New("The video service kept closing this stream. Try again.")
		}
		// The session or its file is gone. Fresh playback info opens a new
		// session, and mpv reopens at the same point in the item.
		offset = next
	}
}

// playOnce plays one session. It returns the offset into the item where
// playback stopped, so a closed session can reopen there.
func (f *films) playOnce(ctx context.Context, playback video.Playback, offset time.Duration, details loading.Details, actions <-chan input.Action, stopUnstarted bool) (time.Duration, error) {
	playing, stop := context.WithCancel(ctx)
	defer stop()
	reports := newPlayReport(playback, playback.Request(offset).Start, func(error) { stop() })
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	started := make(chan bool, 1)
	go func() { started <- reports.run(session, 10*time.Second) }()
	request := playback.Request(offset)
	request.Loading = details
	err := f.Player.Play(playing, request, actions, reports.observe)
	cancel()
	reported := <-started
	at := playback.Logical(reports.position())
	if failure := reports.err(); failure != nil && ctx.Err() == nil {
		// The service closed the session or forgot this TV. The old
		// session takes no more reports.
		return at, failure
	}
	failed := err != nil && ctx.Err() == nil
	if failed {
		checkCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		check := playback.Check(checkCtx)
		done()
		if errors.Is(check, video.ErrSessionClosed) || errors.Is(check, video.ErrSignedOut) {
			return at, check
		}
	}
	if reported || stopUnstarted {
		// Send what is queued, in order, then the stop, all within one
		// deadline so leaving playback stays quick. Jellyfin can start a
		// transcode while mpv is still loading.
		reportCtx, finish := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer finish()
		reports.finish(reportCtx, failed)
	}
	return at, err
}
