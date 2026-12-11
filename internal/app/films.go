package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/playback/loading"
)

type FilmsOptions struct {
	Client           *jellyfin.Client
	Player           *mpv.Player
	SessionPath      string
	AudioLanguage    string
	SubtitleLanguage string
	LibraryLanguages map[string]jellyfin.Languages
}

type films struct {
	FilmsOptions
}

func newFilms(opts FilmsOptions) *films { return &films{opts} }

const filmPageSize = 40

func link(title, detail string, open catalogLoader) catalogEntry {
	return catalogEntry{row: browser.Row{Title: title, Detail: detail}, open: open}
}

func command(title string, run catalogAction) catalogEntry {
	return catalogEntry{row: browser.Row{Title: title}, run: run}
}

func (f *films) root(ctx context.Context) (catalogPage, error) {
	saved, err := jellyfin.LoadSession(f.SessionPath)
	if errors.Is(err, os.ErrNotExist) {
		return f.signIn(ctx)
	}
	if err != nil {
		return catalogPage{}, err
	}
	client, err := f.Client.Authenticated(saved)
	if err != nil {
		return f.signIn(ctx)
	}
	libraries, err := client.Libraries(ctx)
	var status *jellyfin.StatusError
	if errors.As(err, &status) && status.Code == http.StatusUnauthorized {
		return f.signIn(ctx)
	}
	if err != nil {
		return catalogPage{}, err
	}
	page := catalogPage{title: "Films and series", entries: []catalogEntry{
		link("Continue watching", "Resume a film or episode", f.collection(client, "Continue watching", "", func(ctx context.Context) ([]jellyfin.Item, error) {
			return client.ContinueWatching(ctx, filmPageSize)
		})),
		link("Next up", "The next episode of a series", f.collection(client, "Next up", "", func(ctx context.Context) ([]jellyfin.Item, error) {
			return client.NextUp(ctx, filmPageSize)
		})),
		link("Search", "Films, series and episodes", searchPage(func(query string) catalogLoader {
			return f.browse(client, "Search results", jellyfin.Browse{Query: query, Limit: filmPageSize})
		})),
	}}
	var firstLibrary string
	for _, library := range libraries {
		switch strings.ToLower(library.CollectionType) {
		case "", "movies", "tvshows", "mixed", "boxsets":
			if firstLibrary == "" {
				firstLibrary = library.ID
			}
			page.entries = append(page.entries, link(library.Name, "Library", f.library(client, library)))
		}
	}
	previewContext, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	shelf := "Continue watching"
	items, err := client.ContinueWatching(previewContext, theme.FilmColumns)
	if err == nil && len(items) == 0 && firstLibrary != "" {
		shelf = "Recently added"
		items, err = client.Latest(previewContext, firstLibrary, theme.FilmColumns)
	}
	page.gallery = &filmgallery.Layout{Navigation: len(page.entries), Shelf: shelf}
	if err != nil {
		page.notice = "Could not load the preview. Open a library to browse."
	} else {
		preview := f.items(client, shelf, "", items)
		page.notice = preview.notice
		if len(preview.entries) > 0 {
			page.initialFocus = len(page.entries)
			page.entries = append(page.entries, preview.entries...)
		}
	}
	return page, nil
}

func (f *films) signIn(ctx context.Context) (catalogPage, error) {
	connection, err := f.Client.BeginQuickConnect(ctx)
	if err != nil {
		return catalogPage{}, err
	}
	page := catalogPage{title: "Sign in to Jellyfin", notice: "Enter the code in Jellyfin Quick Connect on your phone."}
	check := command("Check approval", func(ctx context.Context, _ <-chan input.Action) error {
		approved, err := f.Client.PollQuickConnect(ctx, connection.Secret)
		if err != nil {
			return err
		}
		if !approved {
			return errors.New("Approve the code in Jellyfin, then try again.")
		}
		session, err := f.Client.FinishQuickConnect(ctx, connection.Secret)
		if err != nil {
			return err
		}
		return jellyfin.StoreSession(f.SessionPath, session)
	})
	check.row.Detail = "Code " + connection.Code
	page.entries = []catalogEntry{check, {row: browser.Row{Title: "Get a new code"}, reload: true}}
	return page, nil
}

func searchPage(search func(string) catalogLoader) catalogLoader {
	return func(context.Context) (catalogPage, error) {
		return catalogPage{title: "Search", notice: "Enter a title using the remote, keyboard or phone.", search: search}, nil
	}
}

func (f *films) library(client *jellyfin.Client, library jellyfin.Item) catalogLoader {
	return func(context.Context) (catalogPage, error) {
		return catalogPage{title: library.Name, entries: []catalogEntry{
			link("Browse", "", f.browse(client, library.Name, jellyfin.Browse{ParentID: library.ID, Limit: filmPageSize})),
			link("Recently added", "", f.collection(client, "Recently added", "", func(ctx context.Context) ([]jellyfin.Item, error) {
				return client.Latest(ctx, library.ID, filmPageSize)
			})),
		}}, nil
	}
}

func (f *films) collection(client *jellyfin.Client, title, series string, fetch func(context.Context) ([]jellyfin.Item, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		items, err := fetch(ctx)
		return f.items(client, title, series, items), err
	}
}

func (f *films) browse(client *jellyfin.Client, title string, request jellyfin.Browse) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := client.Browse(ctx, request)
		if err != nil {
			return catalogPage{}, err
		}
		page := f.items(client, title, "", result.Items)
		if request.Start+len(result.Items) < result.TotalRecordCount && len(result.Items) > 0 {
			next := request
			next.Start += len(result.Items)
			page.entries = append(page.entries, link("More", "", f.browse(client, title, next)))
		}
		return page, nil
	}
}

func (f *films) episodes(client *jellyfin.Client, series, season, title string, start int) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		result, err := client.Episodes(ctx, series, season, start, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		page := f.items(client, title, series, result.Items)
		if start+len(result.Items) < result.TotalRecordCount && len(result.Items) > 0 {
			page.entries = append(page.entries, link("More", "", f.episodes(client, series, season, title, start+len(result.Items))))
		}
		return page, nil
	}
}

func (f *films) items(client *jellyfin.Client, title, series string, items []jellyfin.Item) catalogPage {
	page := catalogPage{title: title, gallery: &filmgallery.Layout{Shelf: title}}
	for _, item := range items {
		var open catalogLoader
		detail := ""
		switch item.Type {
		case "Series":
			detail = "Series"
			open = f.collection(client, item.Name, item.ID, func(ctx context.Context) ([]jellyfin.Item, error) {
				return client.Seasons(ctx, item.ID)
			})
		case "Season":
			open = f.episodes(client, series, item.ID, item.Name, 0)
		case "Movie", "Episode":
			open = f.detail(client, item)
			if item.SeriesName != "" {
				detail = fmt.Sprintf("%s · S%d E%d", item.SeriesName, item.ParentIndexNumber, item.IndexNumber)
			} else if item.ProductionYear > 0 {
				detail = fmt.Sprint(item.ProductionYear)
			}
			if item.UserData.Played {
				detail = strings.TrimPrefix(detail+" · Watched", " · ")
			}
		default:
			continue
		}
		entry := link(item.Name, detail, open)
		entry.row.Summary = item.Overview
		position := time.Duration(item.UserData.PlaybackPositionTicks) * 100
		if position >= time.Second && !item.UserData.Played {
			entry.row.Summary = "Resume at " + position.Truncate(time.Second).String()
			if item.Overview != "" {
				entry.row.Summary += "  ·  " + item.Overview
			}
		}
		page.entries = append(page.entries, filmArt(client, item, entry))
	}
	if len(page.entries) == 0 {
		page.notice = "Nothing to show here yet."
	}
	return page
}

func filmArt(client *jellyfin.Client, item jellyfin.Item, entry catalogEntry) catalogEntry {
	if tag := item.ImageTags["Primary"]; tag != "" {
		entry.artID = item.ID + ":" + tag
		if item.Type == "Episode" {
			entry.artSize = image.Pt(theme.BrowserPosterWidth, theme.BrowserEpisodeHeight)
		}
		size := mediaArtSize(entry)
		entry.art = func(ctx context.Context) (io.ReadCloser, error) {
			return client.Poster(ctx, item.ID, size.X, size.Y)
		}
	}
	return entry
}

func (f *films) detail(client *jellyfin.Client, previous jellyfin.Item) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		item, err := client.Item(ctx, previous.ID)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: item.Name}
		start := time.Duration(item.UserData.PlaybackPositionTicks) * 100
		add := func(label string, offset time.Duration) {
			entry := catalogEntry{
				row: browser.Row{Title: label, Summary: item.Overview},
				play: func(ctx context.Context, actions <-chan input.Action, art image.Image) error {
					return f.play(ctx, client, item, offset, art, actions)
				},
			}
			page.entries = append(page.entries, filmArt(client, item, entry))
		}
		if start >= time.Second {
			add("Resume at "+start.Truncate(time.Second).String(), start)
			add("Play from the beginning", 0)
		} else {
			add("Play", 0)
		}
		return page, nil
	}
}

func (f *films) play(ctx context.Context, client *jellyfin.Client, item jellyfin.Item, offset time.Duration, art image.Image, actions <-chan input.Action) error {
	if f.Player == nil {
		return errors.New("Video playback is unavailable.")
	}
	languages := jellyfin.Languages{Audio: f.AudioLanguage, Subtitles: f.SubtitleLanguage}
	if len(f.LibraryLanguages) > 0 {
		parents, err := client.Ancestors(ctx, item.ID)
		if err != nil {
			return err
		}
		for _, parent := range parents {
			preference, ok := f.LibraryLanguages[strings.ToLower(parent.Name)]
			if !ok {
				preference, ok = f.LibraryLanguages[strings.ToLower(parent.ID)]
			}
			if ok {
				languages = preference
				break
			}
		}
	}
	playback, err := client.PreparePlaybackWithLanguages(ctx, item.ID, languages)
	if err != nil {
		return err
	}
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	var lock sync.Mutex
	state := jellyfin.PlaybackState{Position: offset}
	ready := make(chan struct{}, 1)
	snapshot := func() jellyfin.PlaybackState {
		lock.Lock()
		defer lock.Unlock()
		return state
	}
	started := make(chan bool, 1)
	go func() {
		select {
		case <-session.Done():
			started <- false
			return
		case <-ready:
		}
		_ = client.Started(session, playback, snapshot())
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		defer func() { started <- true }()
		for {
			select {
			case <-session.Done():
				return
			case <-ticker.C:
				_ = client.Progress(session, playback, snapshot())
			}
		}
	}()
	request := mpv.Request{
		Source: playback.URL, Headers: playback.Headers, HDR: playback.HDR, HDR10Scanout: playback.HDR10Scanout, FrameRate: playback.FrameRate, Start: offset,
		AudioLanguage: languages.Audio, SubtitleLanguage: languages.Subtitles,
		SubtitlesDisabled: strings.EqualFold(languages.Subtitles, "off"),
		Loading: loading.Details{Title: item.Name, Series: item.SeriesName, Season: item.ParentIndexNumber,
			Episode: item.IndexNumber, Resume: offset, Artwork: art},
	}
	var playing bool
	err = f.Player.Play(ctx, request, actions, func(event mpv.Event) {
		lock.Lock()
		defer lock.Unlock()
		switch event.Kind {
		case mpv.PlaybackStarted:
			playing = true
			select {
			case ready <- struct{}{}:
			default:
			}
		case mpv.PropertyChanged:
			if !playing {
				return
			}
			switch event.Property {
			case "time-pos":
				var seconds *float64
				if json.Unmarshal(event.Data, &seconds) == nil && seconds != nil && *seconds >= 0 {
					state.Position = time.Duration(*seconds * float64(time.Second))
				}
			case "pause":
				_ = json.Unmarshal(event.Data, &state.Paused)
			}
		}
	})
	cancel()
	reported := <-started
	if reported {
		reportCtx, finish := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer finish()
		final := snapshot()
		final.Failed = err != nil && ctx.Err() == nil
		_ = client.Stopped(reportCtx, playback, final)
	}
	return err
}
