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
	gameAutosave *gameAutosave
	films        *films
	music        *music.Client
	musicVideo   musicVideoPlayer
	gamesOpening func() *catalogPage // without a library
}

type dashboardFilms struct {
	library homecards.LibraryState
	items   []homecards.Resume
	play    []catalogAction
	art     map[string]image.Image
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
		if item.Kind != video.Film && item.Kind != video.Episode {
			continue
		}
		item = f.dashboardResume(ctx, client, item)
		if item.Resume <= 0 {
			continue
		}
		offset := item.Resume
		resume := dashboardCopy(item)
		resume.Artwork = dashboardFilmArt(ctx, client, item, previous.art, result.art)
		result.items = append(result.items, resume)
		result.play = append(result.play, func(ctx context.Context, actions <-chan input.Action) error {
			return f.play(ctx, client, item, offset, resume.Artwork, actions)
		})
	}
	return result
}

// Consult the title after playing it. The resume shelf can still be serving
// the older position even when the title already has the new one.
func (f *films) dashboardResume(ctx context.Context, client video.Catalog, listed video.Item) video.Item {
	f.mu.Lock()
	played := f.recentPlayback[listed.ID]
	f.mu.Unlock()
	if played.IsZero() || f.clock().Sub(played) > time.Hour {
		return listed
	}
	current, err := client.Item(ctx, listed.ID)
	if err != nil || current.ID != listed.ID {
		return listed
	}
	if current.Resume == listed.Resume {
		f.mu.Lock()
		if f.recentPlayback[listed.ID] == played {
			delete(f.recentPlayback, listed.ID)
		}
		f.mu.Unlock()
	}
	listed.Resume = current.Resume
	return listed
}

func (f *films) recordPlayback(id string) {
	now := f.clock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.recentPlayback == nil {
		f.recentPlayback = make(map[string]time.Time)
	}
	for id, played := range f.recentPlayback {
		if now.Sub(played) > time.Hour {
			delete(f.recentPlayback, id)
		}
	}
	f.recentPlayback[id] = now
}

func dashboardTime(offset time.Duration) string {
	total := int64(offset / time.Second)
	if total >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", total/3600, total/60%60, total%60)
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func dashboardFilmArt(ctx context.Context, client video.Catalog, item video.Item, previous, current map[string]image.Image) image.Image {
	size := image.Pt(theme.HomeTileWidth, theme.HomeTileHeight)
	if item.HasBackdrop {
		key := item.ID + "/backdrop/" + item.Backdrop
		img := previous[key]
		if img == nil {
			img = dashboardCover(size, artwork.Crop, func() (io.ReadCloser, error) { return client.Artwork(ctx, item, video.Backdrop, 640, 360) })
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
		img = dashboardCover(size, artwork.Crop, func() (io.ReadCloser, error) { return client.Artwork(ctx, item, video.Primary, 640, 600) })
	}
	if img != nil {
		current[key] = img
	}
	return img
}

func loadDashboardMusic(ctx context.Context, client *music.Client) homecards.Music {
	state, err := client.State(ctx)
	if err != nil || state.Track == nil || state.State == api.Stopped {
		return homecards.Music{}
	}
	item := homecards.Music{
		Title: state.Track.Title, Artist: state.Track.Artist,
		Paused: state.State != api.Playing && state.State != api.Loading,
	}
	if item.Title == "" {
		item.Title = "Unknown track"
	}
	return item
}

// dashboardCopy words what the shelf knows about a title.
func dashboardCopy(item video.Item) homecards.Resume {
	result := homecards.Resume{ID: item.ID, Title: item.Title, Meta: "Film", Left: "Resume at " + dashboardTime(item.Resume)}
	result.Detail = result.Left
	if item.Duration > 0 {
		result.Progress = min(1, float64(item.Resume)/float64(item.Duration))
	}
	if left := item.Duration - item.Resume; left > 0 {
		result.Left, result.Detail = dashboardLeft(left, "minute"), dashboardLeft(left, "min")
	}
	if item.Kind == video.Episode {
		result.Meta = "Episode"
		if item.Episode > 0 {
			result.Meta = fmt.Sprintf("Season %d, episode %d", item.Season, item.Episode)
			result.Detail = result.Meta
		}
	}
	return result
}

// dashboardLeft counts a part of a minute as a whole one.
func dashboardLeft(left time.Duration, minute string) string {
	minutes := int((left + time.Minute - 1) / time.Minute)
	if minutes >= 60 {
		return fmt.Sprintf("%d h %d min left", minutes/60, minutes%60)
	}
	if minute == "minute" && minutes != 1 {
		minute = "minutes"
	}
	return fmt.Sprintf("%d %s left", minutes, minute)
}

func dashboardCover(size image.Point, resize func(io.Reader, image.Point) (image.Image, error), open func() (io.ReadCloser, error)) image.Image {
	body, err := open()
	if err != nil {
		return nil
	}
	defer body.Close()
	img, _ := resize(io.LimitReader(body, coverLimit), size)
	return img
}
