package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/video"
)

type detailCatalog struct {
	playbackCatalog
	items map[string]video.Item
}

func (c *detailCatalog) Item(_ context.Context, id string) (video.Item, error) {
	return c.items[id], nil
}

func TestEpisodeDetailKeepsPlaybackChoices(t *testing.T) {
	first := video.Item{
		ID: "first", Kind: video.Episode, Title: "One Ocean", SeriesTitle: "Blue Planet II",
		Season: 1, Episode: 1, Resume: 70 * time.Second, Duration: 50 * time.Minute, HasArt: true,
	}
	second := video.Item{ID: "second", Kind: video.Episode, Title: "The Deep", Watched: true}
	client := &detailCatalog{items: map[string]video.Item{first.ID: first, second.ID: second}}
	for _, session := range []string{"resume", "restart"} {
		client.sessions = append(client.sessions, &fakePlayback{session: session, log: &reportLog{}})
	}
	fake := &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{
		func(context.Context, func(mpv.Event)) error { return nil },
		func(context.Context, func(mpv.Event)) error { return nil },
	}}
	screen := newFilms(FilmsOptions{Player: fake})
	ctx := t.Context()
	page, err := screen.episodeDetail(client, []video.Item{first, second}, 0)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !page.detail.Episode || page.detail.Breadcrumb != first.SeriesTitle ||
		!slices.Equal(page.detail.Actions, []filmdetail.Action{{Label: "Resume", Kind: filmdetail.Play}, {Label: "From the start", Kind: filmdetail.Restart}, {Label: "Next episode", Kind: filmdetail.NextEpisode}}) ||
		page.detailArt[0].art == nil {
		t.Fatalf("episode details = %+v", page.detail)
	}
	if page.detail.Left != "49 min left" || !slices.Equal(page.detail.Metadata, []string{"Season 1", "Episode 1", "50 min"}) {
		t.Fatalf("left %q, metadata %q", page.detail.Left, page.detail.Metadata)
	}
	for i := range 2 {
		if err := page.entries[i].play(ctx, make(chan input.Action), nil); err != nil {
			t.Fatal(err)
		}
	}
	if fake.requests[0].Start != first.Resume || fake.requests[1].Start != 0 {
		t.Fatalf("resume = %s, restart = %s", fake.requests[0].Start, fake.requests[1].Start)
	}
	next := page.entries[2]
	if !next.replace {
		t.Fatal("next episode should keep Back returning to the season")
	}
	nextPage, err := next.open(ctx)
	if err != nil || nextPage.title != second.Title || !slices.Equal(nextPage.detail.Actions, []filmdetail.Action{{Label: "Play", Kind: filmdetail.Play}}) ||
		nextPage.detail.Progress != 0 {
		t.Fatalf("next episode = %+v, %v", nextPage.detail, err)
	}
}

func TestFilmSynopsisFallsBackToBrowse(t *testing.T) {
	film := video.Item{ID: "film", Title: "The Forest", Kind: video.Film}
	client := &detailCatalog{items: map[string]video.Item{film.ID: film}}
	film.Overview = "A journey through the forest."
	page, err := newFilms(FilmsOptions{}).detail(client, film, nil, 0)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if page.detail.Overview != film.Overview {
		t.Fatalf("synopsis = %q, want %q", page.detail.Overview, film.Overview)
	}
}
