package app

import (
	"context"
	"fmt"
	"image"
	"io"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer"
	"github.com/NickBevers/iglo-music/api"
)

type musicScreen struct{ client *music.Client }

func (m musicScreen) library(context.Context) (catalogPage, error) {
	return catalogPage{title: "Library", entries: []catalogEntry{
		link("Albums", "", m.albums),
		link("Artists", "", m.artists),
		link("Genres", "", m.genres),
		link("Playlists", "", m.playlists),
		link("Search", "Artists, albums and tracks", searchPage(m.search)),
	}}, nil
}

func (m musicScreen) nowPlaying(ctx context.Context) (catalogPage, error) {
	player := &musicplayer.State{}
	page := catalogPage{title: "Now playing", refresh: 2 * time.Second, player: player, entries: []catalogEntry{
		{row: browser.Row{Title: "Now playing"}, reload: true},
		link("Queue", "", m.queue),
		link("Library", "", m.library),
	}}
	state, err := m.client.State(ctx)
	if err != nil {
		return page, nil
	}
	player.Connected = true
	if state.Track == nil {
		page.notice = "Choose a track from Library."
		return page, nil
	}
	track := *state.Track
	if state.Index >= 0 && state.Index < len(state.Queue)-1 {
		player.Upcoming = state.Queue[state.Index+1].Title
	}
	player.Title, player.Artist, player.Album = track.Title, track.Artist, track.Album
	if player.Title == "" {
		player.Title = "Unknown track"
	}
	player.Playing = state.State == api.Playing || state.State == api.Loading
	player.Position, player.Duration = trackTime(state.Position), trackTime(track.Duration)
	if track.Duration > 0 {
		player.Progress = int(math.Round(1000 * min(1, max(0, state.Position/track.Duration))))
	}
	if state.Error != "" {
		page.notice = "The player could not finish this track."
	}
	page.entries = append(page.entries,
		m.act("Previous", m.client.Previous),
		m.act("Play or pause", m.client.Toggle),
		m.act("Next", m.client.Next),
		m.act("Stop", m.client.Stop),
	)
	page.initialFocus = musicplayer.Toggle
	for i, entry := range page.entries {
		entry = m.cover(track.AlbumID, entry)
		entry.artSize = image.Pt(theme.MusicCoverSize, theme.MusicCoverSize)
		page.entries[i] = entry
	}
	return page, nil
}

func trackTime(seconds float64) string {
	total := max(0, int(seconds))
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func (m musicScreen) queue(ctx context.Context) (catalogPage, error) {
	state, err := m.client.State(ctx)
	if err != nil {
		return catalogPage{}, err
	}
	page := catalogPage{title: "Queue", notice: fmt.Sprintf("%d tracks", len(state.Queue)), refresh: 3 * time.Second}
	shuffle := "Off"
	if state.Shuffle {
		shuffle = "On"
	}
	repeat := api.RepeatAll
	switch state.Repeat {
	case api.RepeatAll:
		repeat = api.RepeatOne
	case api.RepeatOne:
		repeat = api.RepeatOff
	}
	page.entries = []catalogEntry{
		m.act("Shuffle · "+shuffle, func(ctx context.Context) error { return m.client.Shuffle(ctx, !state.Shuffle) }),
		m.act("Repeat · "+string(state.Repeat), func(ctx context.Context) error { return m.client.Repeat(ctx, repeat) }),
	}
	for i, track := range state.Queue {
		detail := track.Artist
		if i == state.Index {
			detail = "Current · " + detail
		}
		page.entries = append(page.entries, m.cover(track.AlbumID, link(track.Title, detail, m.queueTrack(track, i))))
	}
	if len(state.Queue) > 0 {
		page.entries = append(page.entries, link("Clear queue", "", func(context.Context) (catalogPage, error) {
			return catalogPage{title: "Clear queue", entries: []catalogEntry{m.act("Confirm clear queue", m.client.Clear)}}, nil
		}))
	}
	return page, nil
}

func (m musicScreen) queueTrack(track api.Track, index int) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		state, err := m.client.State(ctx)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: track.Title}
		if index >= len(state.Queue) || state.Queue[index].ID != track.ID {
			page.notice = "The queue changed. Return to the queue to select a track."
			return page, nil
		}
		guard := func(action func(context.Context) error) func(context.Context) error {
			return func(ctx context.Context) error {
				fresh, err := m.client.State(ctx)
				if err != nil {
					return err
				}
				if fresh.Version != state.Version &&
					(index >= len(fresh.Queue) || fresh.Queue[index].ID != track.ID || len(fresh.Queue) != len(state.Queue)) {
					return fmt.Errorf("The queue changed. Return to the queue to select a track.")
				}
				return action(ctx)
			}
		}
		page.entries = append(page.entries, m.cover(track.AlbumID, m.act("Play this track", guard(func(ctx context.Context) error { return m.client.Jump(ctx, index) }))))
		if index > 0 {
			page.entries = append(page.entries, m.act("Move up", guard(func(ctx context.Context) error { return m.client.Move(ctx, index, index-1) })))
		}
		if index+1 < len(state.Queue) {
			page.entries = append(page.entries, m.act("Move down", guard(func(ctx context.Context) error { return m.client.Move(ctx, index, index+1) })))
		}
		page.entries = append(page.entries, m.act("Remove from queue", guard(func(ctx context.Context) error { return m.client.Remove(ctx, index) })))
		return page, nil
	}
}

func (m musicScreen) artists(ctx context.Context) (catalogPage, error) {
	values, err := m.client.Artists(ctx)
	page := catalogPage{title: "Artists"}
	for _, artist := range values {
		page.entries = append(page.entries, m.artistLink(artist))
	}
	return musicEmpty(page), err
}

func (m musicScreen) artistLink(artist api.Artist) catalogEntry {
	return link(artist.Name, fmt.Sprintf("%d albums", artist.Albums), func(ctx context.Context) (catalogPage, error) {
		view, err := m.client.Artist(ctx, artist.ID)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: artist.Name, entries: []catalogEntry{link("All tracks", "", m.trackPage(artist.Name, func(ctx context.Context) ([]api.Track, error) { return m.client.ArtistTracks(ctx, artist.ID) }))}}
		for _, album := range view.AlbumList {
			page.entries = append(page.entries, m.albumLink(album))
		}
		return page, nil
	})
}

func (m musicScreen) albums(ctx context.Context) (catalogPage, error) {
	values, err := m.client.Albums(ctx)
	page := catalogPage{title: "Albums"}
	for _, album := range values {
		page.entries = append(page.entries, m.albumLink(album))
	}
	return musicEmpty(page), err
}

func (m musicScreen) albumLink(album api.Album) catalogEntry {
	entry := link(album.Name, album.Artist, m.trackPage(album.Name, func(ctx context.Context) ([]api.Track, error) {
		value, err := m.client.Album(ctx, album.ID)
		return value.TrackList, err
	}))
	if album.Cover != "" {
		entry = m.cover(album.ID, entry)
	}
	return entry
}

func (m musicScreen) genres(ctx context.Context) (catalogPage, error) {
	values, err := m.client.Genres(ctx)
	page := catalogPage{title: "Genres"}
	for _, genre := range values {
		page.entries = append(page.entries, link(genre.Name, fmt.Sprintf("%d tracks", genre.Tracks), func(ctx context.Context) (catalogPage, error) {
			view, err := m.client.Genre(ctx, genre.ID)
			if err != nil {
				return catalogPage{}, err
			}
			group := catalogPage{title: genre.Name, entries: []catalogEntry{link("All tracks", "", m.trackPage(genre.Name, func(ctx context.Context) ([]api.Track, error) { return m.client.GenreTracks(ctx, genre.ID) }))}}
			for _, album := range view.AlbumList {
				group.entries = append(group.entries, m.albumLink(album))
			}
			return group, nil
		}))
	}
	return musicEmpty(page), err
}

func (m musicScreen) playlists(ctx context.Context) (catalogPage, error) {
	values, err := m.client.Playlists(ctx)
	page := catalogPage{title: "Playlists"}
	for _, playlist := range values {
		page.entries = append(page.entries, link(playlist.Name, fmt.Sprintf("%d tracks", playlist.Count), m.trackPage(playlist.Name, func(ctx context.Context) ([]api.Track, error) {
			value, err := m.client.Playlist(ctx, playlist.Name)
			return value.Tracks, err
		})))
	}
	return musicEmpty(page), err
}

func (m musicScreen) search(query string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		values, err := m.client.Search(ctx, query)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: "Search results"}
		for _, artist := range values.Artists {
			value := m.artistLink(artist)
			value.row.Detail = "Artist"
			page.entries = append(page.entries, value)
		}
		for _, album := range values.Albums {
			value := m.albumLink(album)
			value.row.Detail = "Album · " + album.Artist
			page.entries = append(page.entries, value)
		}
		for _, track := range values.Tracks {
			page.entries = append(page.entries, m.trackLink(track, []string{track.ID}, 0))
		}
		return musicEmpty(page), nil
	}
}

func (m musicScreen) trackPage(title string, fetch func(context.Context) ([]api.Track, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		tracks, err := fetch(ctx)
		page := catalogPage{title: title}
		if err != nil || len(tracks) == 0 {
			return musicEmpty(page), err
		}
		ids := make([]string, len(tracks))
		for i, track := range tracks {
			ids[i] = track.ID
		}
		page.entries = []catalogEntry{
			m.act("Play all", func(ctx context.Context) error { return m.client.Play(ctx, api.PlayRequest{Tracks: ids}) }),
			m.act("Shuffle all", func(ctx context.Context) error {
				return m.client.Play(ctx, api.PlayRequest{Tracks: ids, Shuffle: true})
			}),
			m.act("Add all to queue", func(ctx context.Context) error { return m.client.Add(ctx, api.AddRequest{Tracks: ids}) }),
		}
		for i, track := range tracks {
			page.entries = append(page.entries, m.trackLink(track, ids, i))
		}
		return page, nil
	}
}

func (m musicScreen) trackLink(track api.Track, ids []string, index int) catalogEntry {
	return m.cover(track.AlbumID, link(track.Title, track.Artist, func(context.Context) (catalogPage, error) {
		page := catalogPage{title: track.Title, notice: track.Artist}
		for _, entry := range []catalogEntry{
			m.act("Play from here", func(ctx context.Context) error { return m.client.Play(ctx, api.PlayRequest{Tracks: ids, Index: index}) }),
			m.act("Play next", func(ctx context.Context) error {
				return m.client.Add(ctx, api.AddRequest{Tracks: []string{track.ID}, Next: true})
			}),
			m.act("Add to queue", func(ctx context.Context) error { return m.client.Add(ctx, api.AddRequest{Tracks: []string{track.ID}}) }),
		} {
			entry.row.Summary = track.Album
			page.entries = append(page.entries, m.cover(track.AlbumID, entry))
		}
		return page, nil
	}))
}

func (m musicScreen) cover(album string, entry catalogEntry) catalogEntry {
	if album != "" {
		entry.artID = album
		entry.artSize = image.Pt(theme.BrowserPosterWidth, theme.BrowserPosterWidth)
		entry.art = func(ctx context.Context) (io.ReadCloser, error) { return m.client.Cover(ctx, album) }
	}
	return entry
}

func (m musicScreen) act(title string, run func(context.Context) error) catalogEntry {
	return command(title, func(ctx context.Context, _ <-chan input.Action) error { return run(ctx) })
}

func musicEmpty(page catalogPage) catalogPage {
	if len(page.entries) == 0 {
		page.notice = "Nothing to show here yet."
	}
	return page
}

func ControlMusic(ctx context.Context, client *music.Client, action input.Kind) error {
	switch action {
	case input.PlayPause:
		return client.Toggle(ctx)
	case input.Next:
		return client.Next(ctx)
	case input.Previous:
		return client.Previous(ctx)
	case input.Stop:
		return client.Stop(ctx)
	}
	return nil
}

func mediaKey(action input.Kind) bool {
	switch action {
	case input.PlayPause, input.Next, input.Previous, input.Stop:
		return true
	}
	return false
}
