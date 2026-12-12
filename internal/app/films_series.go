package app

import (
	"context"

	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/video"
)

func (f *films) series(client video.Catalog, series video.Item) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		seasons, err := client.Seasons(ctx, series.ID)
		if err != nil {
			return catalogPage{}, err
		}
		if len(seasons.Items) == 0 {
			page := f.items(client, series.Title, series.ID, seasons)
			page.notice = "No seasons available."
			return page, nil
		}
		return f.season(client, series, seasons.Items, 0, "")(ctx)
	}
}

func (f *films) season(client video.Catalog, series video.Item, seasons []video.Item, active int, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		episodes, err := client.Episodes(ctx, series.ID, seasons[active].ID, cursor, filmPageSize)
		if err != nil {
			return catalogPage{}, err
		}
		page := f.items(client, series.Title, series.ID, episodes)
		if episodes.Next != "" && len(episodes.Items) > 0 {
			page.entries = append(page.entries, link("More", "", f.season(client, series, seasons, active, episodes.Next)))
		}
		tabs := make([]catalogEntry, len(seasons))
		for index, season := range seasons {
			tabs[index] = link(season.Title, "", f.season(client, series, seasons, index, ""))
			tabs[index].tab = true
		}
		page.gallery = &filmgallery.Layout{Navigation: len(tabs), Active: active, TabsOnly: true, EpisodeOrder: true, Cards: filmgallery.Rows,
			Offset: episodes.Offset, Total: episodes.Total}
		page.gallery.FollowNav(active)
		page.initialFocus = active
		if cursor != "" && len(page.entries) > 0 {
			page.initialFocus = len(tabs)
		}
		page.entries = append(tabs, page.entries...)
		return page, nil
	}
}
