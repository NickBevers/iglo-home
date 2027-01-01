package app

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/video"
)

func (f *films) series(client video.Catalog, series video.Item) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		resumeCtx, cancel := context.WithTimeout(ctx, theme.FilmSeriesResumeTimeout)
		defer cancel()
		resume := make(chan []video.Item, 1)
		go func(result chan<- []video.Item) {
			page, _ := client.ContinueWatching(resumeCtx, "", filmPageSize)
			result <- page.Items
		}(resume)
		// Some browse responses omit the synopsis. Give details the same
		// deadline as resume to bound the wait for optional metadata.
		current := series
		current.Overview = strings.TrimSpace(series.Overview)
		var details chan string
		if current.Overview == "" {
			details = make(chan string, 1)
			go func(result chan<- string) {
				item, err := client.Item(resumeCtx, series.ID)
				if err != nil {
					result <- ""
					return
				}
				result <- strings.TrimSpace(item.Overview)
			}(details)
		}
		seasons, err := client.Seasons(ctx, series.ID)
		if err != nil {
			return catalogPage{}, err
		}
		var remembered []video.Item
		for details != nil || len(seasons.Items) > 0 && resume != nil {
			select {
			case current.Overview = <-details:
				details = nil
			case remembered = <-resume:
				resume = nil
			case <-resumeCtx.Done():
				if err := ctx.Err(); err != nil {
					return catalogPage{}, err
				}
				details, resume = nil, nil
			}
		}
		if len(seasons.Items) == 0 {
			return f.seriesPage(client, current, nil, video.Page{}, video.Item{}, 0, ""), nil
		}
		active, candidate := seriesResume(series, seasons.Items, remembered)
		return f.loadSeason(ctx, client, current, seasons.Items, active, "", candidate)
	}
}

func seriesResume(series video.Item, seasons, resume []video.Item) (int, video.Item) {
	for _, episode := range resume {
		if episode.Kind != video.Episode || episode.SeriesID != series.ID || episode.Watched || episode.Resume < time.Second {
			continue
		}
		for i, season := range seasons {
			sameID := episode.SeasonID != "" && season.ID == episode.SeasonID
			sameNumber := episode.SeasonID == "" && episode.Season == season.Season && (episode.Numbered || episode.Season > 0)
			if sameID || sameNumber {
				return i, episode
			}
		}
	}
	return 0, video.Item{}
}

func (f *films) season(client video.Catalog, series video.Item, seasons []video.Item, active int, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		return f.loadSeason(ctx, client, series, seasons, active, cursor, video.Item{})
	}
}

func (f *films) loadSeason(ctx context.Context, client video.Catalog, series video.Item, seasons []video.Item, active int, cursor string, candidate video.Item) (catalogPage, error) {
	episodes, err := client.Episodes(ctx, series.ID, seasons[active].ID, cursor, filmPageSize)
	if err != nil {
		return catalogPage{}, err
	}
	if candidate.ID == "" {
		candidate = seasonPlaybackCandidate(episodes.Items)
	}
	return f.seriesPage(client, series, seasons, episodes, candidate, active, cursor), nil
}

func seasonPlaybackCandidate(episodes []video.Item) video.Item {
	var first, unwatched video.Item
	for _, episode := range episodes {
		if episode.Kind != video.Episode {
			continue
		}
		if first.ID == "" {
			first = episode
		}
		if episode.Watched {
			continue
		}
		if episode.Resume >= time.Second {
			return episode
		}
		if unwatched.ID == "" {
			unwatched = episode
		}
	}
	if unwatched.ID != "" {
		return unwatched
	}
	return first
}

func (f *films) seriesPage(client video.Catalog, series video.Item, seasons []video.Item, episodes video.Page, candidate video.Item, active int, cursor string) catalogPage {
	page := f.items(client, series.Title, series.ID, episodes)
	updateSeriesRows(page.entries, episodes.Items)
	if episodes.Next != "" && len(page.entries) > 0 {
		page.entries = append(page.entries, link("More", "", f.season(client, series, seasons, active, episodes.Next)))
	}

	prefix := make([]catalogEntry, len(seasons), len(seasons)+2)
	for i, season := range seasons {
		prefix[i] = link(season.Title, "", f.season(client, series, seasons, i, ""))
		prefix[i].tab, prefix[i].sight = true, season.ID
	}

	hasResume := candidate.Resume >= time.Second && !candidate.Watched
	if candidate.ID != "" {
		label := "Play"
		if hasResume {
			label = "Resume"
		}
		if candidate.Episode > 0 || candidate.Numbered {
			label += fmt.Sprintf(" E%d", candidate.Episode)
		}
		prefix = append(prefix, f.seriesAction(client, candidate, label, hasResume))
		if hasResume {
			prefix = append(prefix, f.seriesAction(client, candidate, "From the start", false))
		}
	}
	if len(seasons) == 0 {
		page.notice = "No seasons available."
	} else if len(episodes.Items) == 0 && !episodes.Scanning {
		page.notice = "No episodes available."
	}
	// The pictures of the series are its background and its colours.
	if series.HasArt || series.Art != "" {
		art := detailArtwork(client, series, video.Primary, series.Art, image.Pt(theme.FilmPrimaryWidth, theme.FilmPrimaryHeight))
		art.artPreview = art.artSize
		page.filmSeriesArt = art
	}
	if series.HasBackdrop || series.Backdrop != "" {
		page.filmSeriesBackdrop = backdropArtwork(client, series, filmpage.Veil{From: theme.FilmVeilFrom, End: theme.FilmVeilEnd})
	}
	state := &filmgallery.Series{Poster: page.filmSeriesArt.artID, Backdrop: page.filmSeriesBackdrop.artID,
		ActionCount: len(prefix) - len(seasons), Metadata: seriesMetadata(series.Year, len(seasons)), Overview: series.Overview,
		EpisodeOverviews: episodeOverviews(episodes.Items)}
	page.gallery = &filmgallery.Layout{Navigation: len(seasons), Active: active, TabsOnly: true, Series: state}
	page.gallery.FollowNav(active)
	page.initialFocus = active
	if candidate.ID != "" {
		page.initialFocus = len(seasons)
	}
	if cursor != "" && len(page.entries) > 0 {
		page.initialFocus = len(prefix)
	}
	page.entries = append(prefix, page.entries...)
	return page
}

func seriesMetadata(year, seasons int) []string {
	parts := []string{"Series"}
	if seasons == 1 {
		parts = append(parts, "1 season")
	} else if seasons > 1 {
		parts = append(parts, fmt.Sprintf("%d seasons", seasons))
	}
	if year > 0 {
		parts = append(parts, fmt.Sprint(year))
	}
	return parts
}

// episodeOverviews is in the order of the rows that items makes.
func episodeOverviews(items []video.Item) []string {
	var all []string
	for _, item := range items {
		switch item.Kind {
		case video.Film, video.Series, video.Season:
			all = append(all, "")
		case video.Episode:
			all = append(all, item.Overview)
		}
	}
	return all
}

func updateSeriesRows(entries []catalogEntry, episodes []video.Item) {
	row := 0
	for _, episode := range episodes {
		switch episode.Kind {
		case video.Film, video.Series, video.Season, video.Episode:
		default:
			continue
		}
		entry := &entries[row]
		row++
		entry.sight = episode.ID
		if episode.Kind != video.Episode {
			continue
		}
		if entry.art != nil {
			entry.artPreview = image.Pt(theme.HomeTileWidth, theme.HomeTileHeight)
		}
		var meta []string
		if episode.Numbered || episode.Episode > 0 {
			meta = append(meta, fmt.Sprintf("Episode %d", episode.Episode))
		}
		if episode.Duration > 0 {
			meta = append(meta, fmt.Sprintf("%d min", int((episode.Duration+time.Minute-1)/time.Minute)))
		}
		entry.row.Detail = strings.Join(meta, " · ")
		// The summary is the tag on the picture of a started episode.
		var position filmdetail.State
		if !episode.Watched {
			showPosition(&position, episode.Resume, episode.Duration)
		}
		entry.row.Summary = position.Left
	}
}

func (f *films) seriesAction(client video.Catalog, target video.Item, label string, resume bool) catalogEntry {
	entry := link(label, "", nil)
	entry.sight = target.ID
	entry.play = func(ctx context.Context, actions <-chan input.Action, poster image.Image) error {
		item, err := client.Item(ctx, target.ID)
		if err != nil {
			return err
		}
		return f.playDetail(ctx, client, item, nil, resume, poster, actions)
	}
	return entry
}
