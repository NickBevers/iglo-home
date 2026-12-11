package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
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
	saved, err := jellyfin.LoadSession(f.SessionPath)
	if errors.Is(err, os.ErrNotExist) {
		return dashboardFilms{library: homecards.SignIn}
	}
	if err != nil {
		return dashboardFilms{library: homecards.Disconnected}
	}
	client, err := f.Client.Authenticated(saved)
	if err != nil {
		return dashboardFilms{library: homecards.SignIn}
	}
	items, err := client.ContinueWatching(ctx, theme.DashboardTiles)
	var status *jellyfin.StatusError
	if errors.As(err, &status) && status.Code == http.StatusUnauthorized {
		return dashboardFilms{library: homecards.SignIn}
	}
	if err != nil {
		return dashboardFilms{library: homecards.Disconnected, art: previous.art}
	}
	result := dashboardFilms{library: homecards.Connected, art: make(map[string]image.Image)}
	for _, item := range items {
		if len(result.items) == theme.DashboardTiles {
			break
		}
		ticks := item.UserData.PlaybackPositionTicks
		if ticks <= 0 || (item.Type != "Movie" && item.Type != "Episode") {
			continue
		}
		offset := time.Duration(min(ticks, (1<<63-1)/100)) * 100
		detail := "Resume at " + dashboardTime(offset)
		if item.Type == "Episode" && item.IndexNumber > 0 {
			detail = fmt.Sprintf("S%d E%d · %s", item.ParentIndexNumber, item.IndexNumber, detail)
		}
		resume := homecards.Resume{ID: item.ID, Title: item.Name, Detail: detail}
		if item.RunTimeTicks > 0 {
			resume.Progress = min(1, float64(ticks)/float64(item.RunTimeTicks))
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

func dashboardFilmArt(ctx context.Context, client *jellyfin.Client, item jellyfin.Item, previous, current map[string]image.Image) image.Image {
	size := image.Pt(theme.DashboardTileWidth-2*theme.FocusRing, theme.DashboardArtHeight-theme.FocusRing)
	if len(item.BackdropImageTags) > 0 {
		key := item.ID + "/backdrop/" + item.BackdropImageTags[0]
		img := previous[key]
		if img == nil {
			img = dashboardCover(size, func() (io.ReadCloser, error) { return client.Backdrop(ctx, item.ID, 640, 360) })
		}
		if img != nil {
			current[key] = img
			return img
		}
	}
	tag, ok := item.ImageTags["Primary"]
	if !ok {
		return nil
	}
	key := item.ID + "/primary/" + tag
	img := previous[key]
	if img == nil {
		img = dashboardCover(size, func() (io.ReadCloser, error) { return client.Poster(ctx, item.ID, 640, 600) })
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
