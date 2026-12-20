package app

import (
	"context"
	"fmt"
	"image"
	"io"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicbrowse"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer"
	"github.com/NickBevers/iglo-music/api"
)

type musicScreen struct{ client *music.Client }

func (m musicScreen) entry(ctx context.Context) (catalogPage, error) {
	state, err := m.client.State(ctx)
	if err == nil && (state.State == api.Playing || state.State == api.Loading) {
		// Only choose the opening screen once. A pause must leave the player visible.
		page, err := m.nowPlaying(ctx)
		page.refreshLoader = m.nowPlaying
		return page, err
	}
	return m.library(ctx)
}

func (m musicScreen) library(ctx context.Context) (catalogPage, error) {
	var tracks []api.Track
	var albums []api.Album
	var playlists []api.Playlist
	var tracksErr, albumsErr, playlistsErr error
	var group sync.WaitGroup
	group.Go(func() { tracks, tracksErr = m.client.Tracks(ctx) })
	group.Go(func() { albums, albumsErr = m.client.Albums(ctx) })
	group.Go(func() { playlists, playlistsErr = m.client.Playlists(ctx) })
	group.Wait()

	layout := &musicbrowse.Layout{HeaderSearch: true}
	page := catalogPage{title: "Iglo Music", musicBrowse: layout, entries: []catalogEntry{
		link("Now playing", "", m.nowPlaying),
		m.queueLink(),
		link("All albums", "", m.albums),
		link("Songs", "", m.trackPage("Songs", m.client.Tracks)),
		link("Artists", "", m.artists),
		link("Genres", "", m.genres),
		link("Playlists", "", m.playlists),
		link("Search", "", searchPage(m.search)),
	}}
	layout.Nav = len(page.entries)
	albumArt := make(map[string]bool, len(albums))
	for _, album := range albums {
		albumArt[album.ID] = album.Cover != ""
	}
	addShelf := func(title string, entries []catalogEntry, cards bool) {
		if len(entries) == 0 {
			return
		}
		shelf := musicbrowse.Shelf{Title: title, Start: len(page.entries), Columns: 2, RowsPerColumn: 4, Cards: cards}
		if cards {
			shelf.Columns, shelf.RowsPerColumn = 4, 1
		}
		page.entries = append(page.entries, entries...)
		shelf.End = len(page.entries)
		layout.Shelves = append(layout.Shelves, shelf)
	}
	songEntries := func(tracks []api.Track) []catalogEntry {
		ids := trackIDs(tracks)
		entries := make([]catalogEntry, 0, len(tracks))
		for i, track := range tracks {
			entries = append(entries, m.trackLink(track, ids, i))
		}
		return entries
	}
	if len(tracks) > 0 {
		preview := selectArtworkPreview(tracks, 16, func(track api.Track) bool { return albumArt[track.AlbumID] })
		songs := songEntries(preview)
		if len(tracks) > len(preview) {
			songs = append(songs, link("All songs", "Browse the full library", m.trackPage("Songs", m.client.Tracks)))
		}
		addShelf("Quick picks", songs, false)
	}
	if len(albums) > 0 {
		var entries []catalogEntry
		preview := selectArtworkPreview(albums, 12, func(album api.Album) bool { return album.Cover != "" })
		for _, album := range preview {
			entries = append(entries, m.albumLink(album))
		}
		addShelf("Albums", entries, true)
	}
	if len(playlists) > 0 {
		var entries []catalogEntry
		limit := min(12, len(playlists))
		for _, playlist := range playlists[:limit] {
			entries = append(entries, m.playlistLink(playlist))
		}
		if limit < len(playlists) {
			entries = append(entries, link("All playlists", "", m.playlists))
		}
		addShelf("Your playlists", entries, true)
	}
	addShelf("Recently added", songEntries(recentMusicTracks(tracks, 16)), false)
	switch {
	case len(page.entries) > layout.Nav:
		page.initialFocus = layout.Nav
	case tracksErr != nil || albumsErr != nil || playlistsErr != nil:
		page.notice = "Music library unavailable. Check your connection."
	default:
		page.notice = "Your library is empty."
	}
	return page, nil
}

func selectArtworkPreview[T any](items []T, limit int, hasArtwork func(T) bool) []T {
	preview := make([]T, 0, min(len(items), limit))
	for _, covered := range []bool{true, false} {
		for _, item := range items {
			if len(preview) == limit {
				return preview
			}
			if hasArtwork(item) == covered {
				preview = append(preview, item)
			}
		}
	}
	return preview
}

func recentMusicTracks(tracks []api.Track, limit int) []api.Track {
	type addition struct {
		track api.Track
		at    time.Time
	}
	var additions []addition
	for _, track := range tracks {
		if at, err := time.Parse(time.RFC3339, track.Added); err == nil {
			additions = append(additions, addition{track, at})
		}
	}
	slices.SortStableFunc(additions, func(a, b addition) int { return b.at.Compare(a.at) })
	additions = additions[:min(len(additions), limit)]
	recent := make([]api.Track, 0, len(additions))
	for _, addition := range additions {
		recent = append(recent, addition.track)
	}
	return recent
}

func trackIDs(tracks []api.Track) []string {
	ids := make([]string, len(tracks))
	for i, track := range tracks {
		ids[i] = track.ID
	}
	return ids
}

func musicPage(page catalogPage, columns int) catalogPage {
	page = musicEmpty(page)
	page.musicBrowse = &musicbrowse.Layout{}
	if len(page.entries) > 0 {
		page.musicBrowse.Shelves = []musicbrowse.Shelf{{Start: 0, End: len(page.entries), Columns: columns, Cards: columns > 1}}
	}
	return page
}

func (m musicScreen) nowPlaying(ctx context.Context) (catalogPage, error) {
	player := &musicplayer.State{}
	page := catalogPage{title: "Now playing", refresh: 2 * time.Second, player: player, entries: []catalogEntry{
		m.queueLink(),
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

func (m musicScreen) queueTrack(track api.Track, index int) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		state, err := m.client.State(ctx)
		if err != nil {
			return catalogPage{}, err
		}
		page := queueActions(track.Title, track.Artist)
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
		page.entries = append(page.entries, m.playAction("Play this track", guard(func(ctx context.Context) error { return m.client.Jump(ctx, index) })))
		if index > 0 {
			page.entries = append(page.entries, m.act("Move up", guard(func(ctx context.Context) error { return m.client.Move(ctx, index, index-1) })))
		}
		if index+1 < len(state.Queue) {
			page.entries = append(page.entries, m.act("Move down", guard(func(ctx context.Context) error { return m.client.Move(ctx, index, index+1) })))
		}
		page.entries = append(page.entries, m.act("Remove from queue", guard(func(ctx context.Context) error { return m.client.Remove(ctx, index) })))
		page.musicBrowse.Shelves = queueRows(0, len(page.entries))
		return page, nil
	}
}

func (m musicScreen) albums(ctx context.Context) (catalogPage, error) {
	values, err := m.client.Albums(ctx)
	page := catalogPage{title: "All albums"}
	for _, album := range values {
		page.entries = append(page.entries, m.albumLink(album))
	}
	return musicPage(page, 5), err
}

func (m musicScreen) albumLink(album api.Album) catalogEntry {
	entry := link(album.Name, album.Artist, m.albumDetail(album.ID))
	if album.Cover != "" {
		entry = m.cover(album.ID, entry)
	}
	return entry
}

func (m musicScreen) playlists(ctx context.Context) (catalogPage, error) {
	values, err := m.client.Playlists(ctx)
	page := catalogPage{title: "Playlists"}
	for _, playlist := range values {
		page.entries = append(page.entries, m.playlistLink(playlist))
	}
	return musicPage(page, 4), err
}

func (m musicScreen) playlistLink(playlist api.Playlist) catalogEntry {
	entry := link(playlist.Name, fmt.Sprintf("%d tracks", playlist.Count), m.trackPage(playlist.Name, func(ctx context.Context) ([]api.Track, error) {
		value, err := m.client.Playlist(ctx, playlist.Name)
		return value.Tracks, err
	}))
	entry.row.Kind = "Playlist"
	return entry
}
func (m musicScreen) search(query string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		values, err := m.client.Search(ctx, query)
		if err != nil {
			return catalogPage{}, err
		}
		layout := &musicbrowse.Layout{}
		page := catalogPage{title: "Search results", musicBrowse: layout}
		appendShelf := func(title string, entries []catalogEntry, columns int, cards bool) {
			if len(entries) == 0 {
				return
			}
			start := len(page.entries)
			page.entries = append(page.entries, entries...)
			layout.Shelves = append(layout.Shelves, musicbrowse.Shelf{Title: title, Start: start, End: len(page.entries), Columns: columns, Cards: cards})
		}
		songs := make([]catalogEntry, 0, len(values.Tracks))
		ids := trackIDs(values.Tracks)
		for i, track := range values.Tracks {
			songs = append(songs, m.trackLink(track, ids, i))
		}
		appendShelf("Songs", songs, 1, false)
		albums := make([]catalogEntry, 0, len(values.Albums))
		for _, album := range values.Albums {
			albums = append(albums, m.albumLink(album))
		}
		appendShelf("Albums", albums, 4, true)
		artists := make([]catalogEntry, 0, len(values.Artists))
		for _, artist := range values.Artists {
			artists = append(artists, m.artistLink(artist))
		}
		appendShelf("Artists", artists, 2, false)
		if len(page.entries) == 0 {
			page.notice = "No matching songs, albums, or artists."
		}
		return page, nil
	}
}

func (m musicScreen) trackPage(title string, fetch func(context.Context) ([]api.Track, error)) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		tracks, err := fetch(ctx)
		page := catalogPage{title: title}
		if err != nil || len(tracks) == 0 {
			return musicPage(page, 1), err
		}
		ids := trackIDs(tracks)
		page.entries = m.collectionActions(ids)
		layout := &musicbrowse.Layout{Nav: len(page.entries)}
		for i, track := range tracks {
			page.entries = append(page.entries, m.trackLink(track, ids, i))
		}
		layout.Shelves = []musicbrowse.Shelf{{Title: "Tracks", Start: layout.Nav, End: len(page.entries), Columns: 1}}
		page.musicBrowse = layout
		page.initialFocus = layout.Nav
		return page, nil
	}
}

func (m musicScreen) collectionActions(ids []string) []catalogEntry {
	actions := []catalogEntry{
		m.playAction("Play all", func(ctx context.Context) error { return m.client.Play(ctx, api.PlayRequest{Tracks: ids}) }),
		m.playAction("Shuffle", func(ctx context.Context) error {
			return m.client.Play(ctx, api.PlayRequest{Tracks: ids, Shuffle: true})
		}),
		m.act("Add to queue", func(ctx context.Context) error { return m.client.Add(ctx, api.AddRequest{Tracks: ids}) }),
	}
	actions[0].row.Kind = musicbrowse.PlayAll
	actions[1].row.Kind = musicbrowse.Shuffle
	actions[2].row.Kind = musicbrowse.AddToQueue
	return actions
}

func (m musicScreen) trackLink(track api.Track, ids []string, index int) catalogEntry {
	entry := m.playAction(track.Title, func(ctx context.Context) error {
		return m.client.Play(ctx, api.PlayRequest{Tracks: ids, Index: index})
	})
	entry.row.Kind, entry.row.Detail, entry.row.Summary = "Track", track.Artist, trackTime(track.Duration)
	if track.Album != "" {
		entry.row.Detail += " · " + track.Album
	}
	return m.cover(track.AlbumID, entry)
}

func (m musicScreen) cover(album string, entry catalogEntry) catalogEntry {
	if album != "" {
		entry.artID = album
		entry.artContain = true
		entry.artSize = image.Pt(theme.BrowserPosterWidth, theme.BrowserPosterWidth)
		entry.art = func(ctx context.Context) (io.ReadCloser, error) { return m.client.Cover(ctx, album) }
	}
	return entry
}

func (m musicScreen) playAction(label string, action func(context.Context) error) catalogEntry {
	entry := m.act(label, action)
	entry.after = m.nowPlaying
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
