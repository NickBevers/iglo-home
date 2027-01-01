package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/video"
)

func (f *films) episodeDetail(client video.Catalog, episodes []video.Item, index int) catalogLoader {
	return f.episodeDetailFrom(client, episodes, index, episodes[index].Episode)
}

func (f *films) episodeDetailFrom(client video.Catalog, episodes []video.Item, index, returnEpisode int) catalogLoader {
	var next catalogLoader
	if index+1 < len(episodes) && episodes[index+1].Kind == video.Episode {
		next = func(ctx context.Context) (catalogPage, error) {
			return f.episodeDetailFrom(client, episodes, index+1, returnEpisode)(ctx)
		}
	}
	return f.detail(client, episodes[index], next, returnEpisode)
}

func (f *films) detail(client video.Catalog, previous video.Item, next catalogLoader, returnEpisode int) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		item, err := client.Item(ctx, previous.ID)
		if err != nil {
			return catalogPage{}, err
		}
		if strings.TrimSpace(item.Overview) == "" {
			item.Overview = previous.Overview
		}
		state := itemDetails(item)
		if returnEpisode > 0 && item.Season > 0 {
			state.ReturnHint = fmt.Sprintf("Episode %d in Season %d", returnEpisode, item.Season)
		}
		page := catalogPage{title: item.Title, detail: &state}
		size := filmdetail.ArtworkSize(state.Episode)
		if item.HasArt || item.Art != "" {
			page.detailArt[0] = detailArtwork(client, item, video.Primary, item.Art, size)
		}
		if item.HasBackdrop || item.Backdrop != "" {
			page.detailArt[1] = backdropArtwork(client, item, filmpage.Veil{From: theme.FilmDetailVeilFrom, End: theme.FilmDetailVeilEnd})
		}
		start := item.Resume
		var fallback *fallbackTitle
		source, canFallback := client.(fallbackSource)
		if f.Fallback != nil && canFallback {
			// A fresh playback verdict still runs when the user presses Play.
			err := source.CheckPlayable(ctx, item.ID, item.Revision)
			switch {
			case errors.Is(err, video.ErrUnplayable):
				fallback = f.findFallback(ctx, source, item)
				if fallback == nil {
					page.notice = err.Error()
				}
			case errors.Is(err, video.ErrSignedOut):
				return catalogPage{}, err
			}
		}
		var hint string
		if fallback != nil {
			start = fallback.item.Resume
			hint = "Plays through Jellyfin"
			page.notice = hint
		}
		// The position is that of the source that will play.
		length := item.Duration
		if fallback != nil {
			length = fallback.item.Duration
		}
		showPosition(&state, start, length)
		add := func(label string, kind filmdetail.ActionKind, resume bool) {
			state.Actions = append(state.Actions, filmdetail.Action{Label: label, Kind: kind})
			page.entries = append(page.entries, catalogEntry{
				row:   browser.Row{Title: label, Detail: hint},
				sight: item.ID,
				play: func(ctx context.Context, actions <-chan input.Action, art image.Image) error {
					return f.playDetail(ctx, client, item, fallback, resume, art, actions)
				},
			})
		}
		if start >= time.Second {
			add("Resume", filmdetail.Play, true)
			add("From the start", filmdetail.Restart, false)
		} else {
			add("Play", filmdetail.Play, false)
		}
		if next != nil {
			state.Actions = append(state.Actions, filmdetail.Action{Label: "Next episode", Kind: filmdetail.NextEpisode})
			entry := link("Next episode", "", next)
			entry.replace, entry.sight = true, item.ID
			page.entries = append(page.entries, entry)
		}
		return page, nil
	}
}

func (f *films) playDetail(ctx context.Context, client video.Catalog, item video.Item, target *fallbackTitle, resume bool, poster image.Image, actions <-chan input.Action) error {
	var offset time.Duration
	if resume && item.Resume >= time.Second {
		offset = item.Resume
	}
	err := f.play(ctx, client, item, offset, poster, actions)
	source, canFallback := client.(fallbackSource)
	if f.Fallback == nil || !canFallback || !errors.Is(err, video.ErrUnplayable) {
		return err
	}
	if target == nil {
		target = f.findFallback(ctx, source, item)
	}
	if target == nil {
		return err
	}
	return f.playFallback(ctx, source, item, target, resume, poster, actions)
}

func itemDetails(item video.Item) filmdetail.State {
	state := filmdetail.State{Title: item.Title, Overview: item.Overview, Episode: item.Kind == video.Episode}
	if state.Episode {
		state.Breadcrumb = item.SeriesTitle
		if item.Season > 0 {
			state.Metadata = append(state.Metadata, fmt.Sprintf("Season %d", item.Season))
		}
		if item.Episode > 0 {
			state.Metadata = append(state.Metadata, fmt.Sprintf("Episode %d", item.Episode))
		}
	} else if item.Year > 0 {
		state.Metadata = append(state.Metadata, fmt.Sprint(item.Year))
	}
	if item.Duration > 0 {
		state.Metadata = append(state.Metadata, runningTime(item.Duration))
	}
	if item.Watched {
		state.Metadata = append(state.Metadata, "Watched")
	}
	return state
}

// showPosition puts where Resume starts below the buttons.
func showPosition(state *filmdetail.State, start, length time.Duration) {
	switch {
	case start < time.Second:
	case length <= 0:
		state.Left = "Stopped at " + dashboardTime(start)
	default:
		state.Progress = min(1, float64(start)/float64(length))
		if left := length - start; left > 0 {
			state.Left = runningTime(left) + " left"
		}
	}
}

// backdropArtwork is a backdrop that fills the screen. Its key is its own, so
// that the small copy of a shelf never stands in for it.
func backdropArtwork(client video.Catalog, item video.Item, veil filmpage.Veil) catalogEntry {
	entry := detailArtwork(client, item, video.Backdrop, item.Backdrop, image.Pt(theme.FilmBackdropWidth, theme.FilmBackdropHeight))
	entry.artID += fmt.Sprintf(":full:%d", veil.End)
	entry.veil = veil
	return entry
}

// runningTime says how long something takes, in whole minutes.
func runningTime(length time.Duration) string {
	return minutesLength(int((length + time.Minute - 1) / time.Minute))
}

// minutesLength writes a number of minutes, with hours from 60 on.
func minutesLength(minutes int) string {
	switch {
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	case minutes%60 == 0:
		return fmt.Sprintf("%d h", minutes/60)
	}
	return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
}

func detailArtwork(client video.Catalog, item video.Item, kind video.ArtKind, revision string, size image.Point) catalogEntry {
	return catalogEntry{
		artID:     fmt.Sprintf("%s:%s:%s", item.ID, kind, revision),
		artStable: revision != "",
		artSize:   size,
		art: func(ctx context.Context) (io.ReadCloser, error) {
			return client.Artwork(ctx, item, kind, size.X, size.Y)
		},
	}
}
