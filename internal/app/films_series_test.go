package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/video"
)

type seriesCatalog struct {
	detailCatalog
	resume, seasons, episodes []video.Item
	requestedSeason           string
}

func (c *seriesCatalog) ContinueWatching(context.Context, string, int) (video.Page, error) {
	return video.Page{Items: c.resume}, nil
}

func (c *seriesCatalog) Seasons(context.Context, string) (video.Page, error) {
	return video.Page{Items: c.seasons}, nil
}

func (c *seriesCatalog) Episodes(_ context.Context, _, season, _ string, _ int) (video.Page, error) {
	c.requestedSeason = season
	return video.Page{Items: c.episodes}, nil
}

func TestSeriesResumeUsesSavedEpisodeAndFreshPosition(t *testing.T) {
	series := video.Item{ID: "show", Kind: video.Series, Title: "The Show", HasArt: true, HasBackdrop: true}
	episode := video.Item{ID: "episode", SeriesID: series.ID, SeasonID: "season2", Kind: video.Episode, Title: "Twelve",
		Episode: 12, Resume: 12*time.Minute + 5*time.Second, Overview: "Twelve happens.", HasArt: true}
	client := &seriesCatalog{
		resume:   []video.Item{episode},
		seasons:  []video.Item{{ID: "season1", Season: 1}, {ID: "season2"}},
		episodes: []video.Item{episode},
	}
	freshEpisode := episode
	freshEpisode.Resume += time.Second
	client.items = map[string]video.Item{episode.ID: freshEpisode}
	for _, session := range []string{"resume", "restart"} {
		client.sessions = append(client.sessions, &fakePlayback{session: session, log: &reportLog{}})
	}
	player := &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{
		func(context.Context, func(mpv.Event)) error { return nil },
		func(context.Context, func(mpv.Event)) error { return nil },
	}}
	screen := newFilms(FilmsOptions{Player: player})
	page, err := screen.series(client, series)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if client.requestedSeason != "season2" || page.gallery.Active != 1 || page.initialFocus != 2 || page.filmSeriesArt.art == nil {
		t.Fatalf("season %q, gallery %+v, focus %d", client.requestedSeason, page.gallery, page.initialFocus)
	}
	state := page.gallery.Series
	if state.Backdrop == "" || page.filmSeriesBackdrop.artSize.X != theme.FilmBackdropWidth ||
		!slices.Equal(state.EpisodeOverviews, []string{episode.Overview}) || page.entries[4].artPreview.X != theme.HomeTileWidth {
		t.Fatalf("series page = %+v, episode art %v", state, page.entries[4].artPreview)
	}
	for i, want := range []string{"Resume E12", "From the start"} {
		entry := page.entries[page.initialFocus+i]
		if entry.row.Title != want {
			t.Fatalf("button %d = %q, want %q", i, entry.row.Title, want)
		}
		if err := entry.play(t.Context(), make(chan input.Action), nil); err != nil {
			t.Fatal(err)
		}
	}
	if player.requests[0].Start != freshEpisode.Resume || player.requests[1].Start != 0 {
		t.Fatalf("resume = %s, restart = %s", player.requests[0].Start, player.requests[1].Start)
	}
}

func TestSeriesSynopsisSurvivesSeasonChanges(t *testing.T) {
	for _, browse := range []string{"", "From browse"} {
		series := video.Item{ID: "show", Kind: video.Series, Title: "The Show", Overview: browse}
		client := &seriesCatalog{seasons: []video.Item{{ID: "first", Season: 1}, {ID: "second", Season: 2}}}
		client.items = map[string]video.Item{"show": {Overview: "From details"}}
		page, err := newFilms(FilmsOptions{}).series(client, series)(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		want := browse
		if want == "" {
			want = "From details"
		}
		if got := page.gallery.Series.Overview; got != want {
			t.Fatalf("first synopsis = %q, want %q", got, want)
		}
		page, err = page.entries[1].open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got := page.gallery.Series.Overview; got != want {
			t.Fatalf("second synopsis = %q, want %q", got, want)
		}
	}
}
