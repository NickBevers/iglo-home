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

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/filmpairing"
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
	mu               sync.Mutex
	pending          *video.SignIn
	polling          bool
	nextPoll         time.Time
	now              func() time.Time
	recentPlayback   map[string]time.Time
	playbackDefaults *playbackDefaults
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
	page := catalogPage{
		title: connection.Title, notice: notice,
		pairing: &filmpairing.State{
			Title: connection.Title, Address: connection.Address,
			Code: connection.Code, CodeLabel: connection.CodeLabel, Instructions: connection.Instructions,
		},
	}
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
			page.entries = append(page.entries, moreEntry(f.list(client, title, series, result.Next, fetch)))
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
	for index, item := range items.Items {
		var open catalogLoader
		detail := ""
		switch item.Kind {
		case video.Series:
			detail = "Series"
			open = f.series(client, item)
		case video.Season:
			open = f.episodes(client, series, item.ID, item.Title)
		case video.Film, video.Episode:
			open = f.detail(client, item, nil, 0)
			if item.Kind == video.Episode && series != "" {
				open = f.episodeDetail(client, items.Items, index)
			}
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
		entry.key, entry.sight = item.ID, item.ID
		switch item.Kind {
		case video.Film:
			entry.row.Kind = "Film"
		case video.Series:
			entry.row.Kind = "Series"
			entry.row.Detail = ""
			if item.Year > 0 {
				entry.row.Detail = fmt.Sprint(item.Year)
			}
		case video.Season:
			entry.row.Kind = "Season"
		case video.Episode:
			entry.row.Kind, entry.row.Wide = "Episode", true
		}
		entry.row.Meta, entry.row.Lead = headline(item, entry.row.Kind)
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

// headline gives the lines above and below the large title of a list.
func headline(item video.Item, kind string) (meta, lead string) {
	meta = kind
	var parts []string
	if item.Kind == video.Episode {
		if item.SeriesTitle != "" {
			meta += "   " + item.SeriesTitle
		}
		if item.Episode > 0 {
			parts = append(parts, fmt.Sprintf("Season %d, episode %d", item.Season, item.Episode))
		}
	} else if item.Year > 0 {
		meta += "   " + fmt.Sprint(item.Year)
	}
	switch {
	case item.Watched:
		parts = append(parts, "Watched")
	case item.Resume >= time.Second && item.Duration > item.Resume:
		parts = append(parts, hours(max(time.Minute, item.Duration-item.Resume))+" left")
	case item.Resume >= time.Second:
		parts = append(parts, "Resume at "+dashboardTime(item.Resume))
	case item.Kind == video.Film && item.Duration >= time.Minute:
		parts = append(parts, hours(item.Duration))
	case len(parts) == 0:
		return meta, strings.Join(strings.Fields(item.Overview), " ")
	}
	return meta, strings.Join(parts, ", ")
}

func hours(length time.Duration) string {
	return minutesLength(int(length.Round(time.Minute) / time.Minute))
}

func filmArt(client video.Catalog, item video.Item, entry catalogEntry) catalogEntry {
	if item.HasArt || item.Art != "" {
		entry.artID = item.ID + ":" + item.Art
		entry.artStable = item.Art != ""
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

// maxReopen bounds how often one play reopens after the service closed
// its session or replaced its file.
const maxReopen = 3

func (f *films) play(ctx context.Context, client video.Catalog, item video.Item, offset time.Duration, art image.Image, actions <-chan input.Action) error {
	if f.Player == nil {
		return errors.New("Video playback is unavailable.")
	}
	languages := video.Languages{Audio: f.AudioLanguage, Subtitles: f.SubtitleLanguage}
	languages, err := f.resolvePlaybackLanguages(ctx, client, item, languages, f.LibraryLanguages)
	if err != nil {
		return err
	}
	return f.playTitle(ctx, item, offset, art, actions, false, func(ctx context.Context) (video.Playback, error) {
		return client.Prepare(ctx, item.ID, languages)
	})
}

func (f *films) resolvePlaybackLanguages(ctx context.Context, client video.Catalog, item video.Item, defaults video.Languages, libraries map[string]video.Languages) (video.Languages, error) {
	keys, err := client.LibraryKeys(ctx, item.ID)
	if err != nil && (len(libraries) != 0 || ctx.Err() != nil || video.SignedOut(err)) {
		return video.Languages{}, err
	}
	category := video.CategoryForPlayback(item.Kind, keys)
	languages := categoryLanguages(category, keys, defaults, libraries)
	saved := f.playbackDefaults.value(category)
	languages = saved.Apply(languages)
	if category == video.MoviesPlayback || category == video.SeriesPlayback {
		dutch := f.playbackDefaults.value(video.DutchPlayback)
		languages.PreferOriginalDutch = languages.PreferOriginalDutch || dutch != (video.TrackDefaults{})
		languages.DutchTrackDefaults = dutch
	}
	return languages, nil
}

func categoryLanguages(category video.PlaybackCategory, keys []string, defaults video.Languages, libraries map[string]video.Languages) video.Languages {
	for _, key := range keys {
		if preference, ok := libraries[strings.ToLower(key)]; ok {
			preference.StrictSubtitles = preference.Subtitles != ""
			return preference
		}
	}
	builtin := category.Defaults()
	if category == video.AnimePlayback || category == video.DutchPlayback {
		return video.Languages{Audio: builtin.Audio, Subtitles: builtin.Subtitles, StrictSubtitles: true}
	}
	custom := defaults.Audio != "" || defaults.Subtitles != ""
	if defaults.Audio == "" {
		defaults.Audio = builtin.Audio
	}
	if defaults.Subtitles == "" {
		defaults.Subtitles = builtin.Subtitles
	}
	defaults.StrictSubtitles = true
	defaults.PreferOriginalDutch = !custom
	return defaults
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
		next, err := f.playOnce(ctx, playback, offset, details, actions, item.ID, stopUnstarted)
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
func (f *films) playOnce(ctx context.Context, playback video.Playback, offset time.Duration, details loading.Details, actions <-chan input.Action, id string, stopUnstarted bool) (time.Duration, error) {
	playing, stop := context.WithCancel(ctx)
	defer stop()
	reports := newPlayReport(playback, playback.Request(offset).Start, func(error) { stop() })
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	started := make(chan bool, 1)
	go func() { started <- reports.run(session, 10*time.Second) }()
	request := playback.Request(offset)
	request.Loading = details
	played, toHome := false, false
	defer func() {
		if played {
			f.recordPlayback(id)
		}
	}()
	err := f.Player.Play(playing, request, actions, func(event mpv.Event) {
		reports.observe(event)
		played = played || event.Kind == mpv.PlaybackStarted
		toHome = toHome || event.Kind == mpv.ReturningHome
	})
	cancel()
	reported := <-started
	at := playback.Logical(reports.position())
	if failure := reports.err(); failure != nil && ctx.Err() == nil && !toHome {
		// The service closed the session or forgot this TV. The old
		// session takes no more reports.
		return at, failure
	}
	failed := err != nil && ctx.Err() == nil && !toHome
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
	if toHome && !errors.Is(err, display.ErrRestore) {
		return at, errReturnHome
	}
	return at, err
}
