package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-home/internal/video"
	"github.com/NickBevers/iglo-music/api"
)

type dashboardSources struct {
	films *films
	music *music.Client
}

type dashboardFilms struct {
	library homecards.LibraryState
	items   []homecards.Resume
	play    []catalogAction
	art     map[string]image.Image
}

type dashboardMusic struct {
	item  homecards.Music
	album string
}

const dashboardTimeout = 5 * time.Second

func dashboardLoad[T any](ctx context.Context, load func(context.Context) T) (<-chan T, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(ctx, dashboardTimeout)
	result := make(chan T, 1)
	go func() {
		defer cancel()
		result <- load(ctx)
	}()
	return result, cancel
}

func (f *films) dashboard(ctx context.Context, previous dashboardFilms) dashboardFilms {
	client, err := f.Provider.Catalog(ctx)
	if errors.Is(err, video.ErrSignedOut) {
		return dashboardFilms{library: homecards.SignIn}
	}
	if err != nil {
		return dashboardFilms{library: homecards.Disconnected}
	}
	page, err := client.ContinueWatching(ctx, "", theme.DashboardTiles)
	if video.SignedOut(err) {
		return dashboardFilms{library: homecards.SignIn}
	}
	if err != nil {
		return dashboardFilms{library: homecards.Disconnected, art: previous.art}
	}
	result := dashboardFilms{library: homecards.Connected, art: make(map[string]image.Image)}
	for _, item := range page.Items {
		if len(result.items) == theme.DashboardTiles {
			break
		}
		if item.Resume <= 0 || (item.Kind != video.Film && item.Kind != video.Episode) {
			continue
		}
		offset := item.Resume
		detail := "Resume at " + dashboardTime(offset)
		if item.Kind == video.Episode && item.Episode > 0 {
			detail = fmt.Sprintf("S%d E%d · %s", item.Season, item.Episode, detail)
		}
		resume := homecards.Resume{ID: item.ID, Title: item.Title, Detail: detail}
		if item.Duration > 0 {
			resume.Progress = min(1, float64(item.Resume)/float64(item.Duration))
		}
		resume.Artwork = dashboardFilmArt(ctx, client, item, previous.art, result.art)
		result.items = append(result.items, resume)
		result.play = append(result.play, func(ctx context.Context, actions <-chan input.Action) error {
			return f.play(ctx, client, item, offset, resume.Artwork, actions)
		})
	}
	return result
}

func dashboardTime(offset time.Duration) string {
	total := int64(offset / time.Second)
	if total >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", total/3600, total/60%60, total%60)
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func dashboardFilmArt(ctx context.Context, client video.Catalog, item video.Item, previous, current map[string]image.Image) image.Image {
	size := image.Pt(theme.DashboardTileWidth-2*theme.FocusRing, theme.DashboardArtHeight-theme.FocusRing)
	if item.HasBackdrop {
		key := item.ID + "/backdrop/" + item.Backdrop
		img := previous[key]
		if img == nil {
			img = dashboardCover(size, func() (io.ReadCloser, error) { return client.Artwork(ctx, item, video.Backdrop, 640, 360) })
		}
		if img != nil {
			current[key] = img
			return img
		}
	}
	if !item.HasArt {
		return nil
	}
	key := item.ID + "/primary/" + item.Art
	img := previous[key]
	if img == nil {
		img = dashboardCover(size, func() (io.ReadCloser, error) { return client.Artwork(ctx, item, video.Primary, 640, 600) })
	}
	if img != nil {
		current[key] = img
	}
	return img
}

func loadDashboardMusic(ctx context.Context, client *music.Client, previous dashboardMusic) dashboardMusic {
	state, err := client.State(ctx)
	if err != nil || state.Track == nil {
		return dashboardMusic{}
	}
	track := state.Track
	item := homecards.Music{
		Title: track.Title, Artist: track.Artist,
		Paused: state.State != api.Playing && state.State != api.Loading,
	}
	if item.Title == "" {
		item.Title = "Unknown track"
	}
	if track.AlbumID != "" {
		if previous.album == track.AlbumID {
			item.Artwork = previous.item.Artwork
		}
		if item.Artwork == nil {
			size := image.Pt(theme.DashboardMusicCover, theme.DashboardMusicCover)
			item.Artwork = dashboardCover(size, func() (io.ReadCloser, error) { return client.Cover(ctx, track.AlbumID) })
		}
	}
	return dashboardMusic{item: item, album: track.AlbumID}
}

func dashboardCover(size image.Point, open func() (io.ReadCloser, error)) image.Image {
	body, err := open()
	if err != nil {
		return nil
	}
	defer body.Close()
	img, _ := artwork.Crop(io.LimitReader(body, coverLimit), size)
	return img
}
