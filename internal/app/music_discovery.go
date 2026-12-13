package app

import (
	"context"
	"fmt"
	"image"
	"strings"
	"sync"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicbrowse"
	"github.com/NickBevers/iglo-home/internal/ui/musicdiscovery"
	"github.com/NickBevers/iglo-music/api"
)

func (m musicScreen) artists(ctx context.Context) (catalogPage, error) {
	artists, err := m.client.Artists(ctx)
	if err != nil {
		return catalogPage{}, err
	}
	albums, _ := m.client.Albums(ctx)
	art := make(map[string]string)
	for _, album := range albums {
		if album.Cover != "" && art[album.ArtistID] == "" {
			art[album.ArtistID] = album.ID
		}
	}
	page := catalogPage{title: "Artists"}
	for _, artist := range artists {
		page.entries = append(page.entries, m.cover(art[artist.ID], m.artistLink(artist)))
	}
	return discoveryDirectory(page, "Artist"), nil
}

func (m musicScreen) artistLink(artist api.Artist) catalogEntry {
	return link(artist.Name, discoverySummary(artist.Albums, artist.Tracks), func(ctx context.Context) (catalogPage, error) {
		return m.discoveryDetail(ctx, artist.Name, "Artist", func(ctx context.Context) ([]api.Album, error) {
			view, err := m.client.Artist(ctx, artist.ID)
			return view.AlbumList, err
		}, func(ctx context.Context) ([]api.Track, error) {
			return m.client.ArtistTracks(ctx, artist.ID)
		})
	})
}

func (m musicScreen) genres(ctx context.Context) (catalogPage, error) {
	genres, err := m.client.Genres(ctx)
	if err != nil {
		return catalogPage{}, err
	}
	albums, _ := m.client.Albums(ctx)
	art := make(map[string]string)
	for _, album := range albums {
		if album.Cover == "" {
			continue
		}
		for _, name := range album.Genres {
			key := strings.ToLower(name)
			if art[key] == "" {
				art[key] = album.ID
			}
		}
	}
	page := catalogPage{title: "Genres"}
	for _, genre := range genres {
		entry := link(genre.Name, discoverySummary(genre.Albums, genre.Tracks), func(ctx context.Context) (catalogPage, error) {
			return m.discoveryDetail(ctx, genre.Name, "Genre", func(ctx context.Context) ([]api.Album, error) {
				view, err := m.client.Genre(ctx, genre.ID)
				return view.AlbumList, err
			}, func(ctx context.Context) ([]api.Track, error) {
				return m.client.GenreTracks(ctx, genre.ID)
			})
		})
		page.entries = append(page.entries, m.cover(art[strings.ToLower(genre.Name)], entry))
	}
	return discoveryDirectory(page, "Genre"), nil
}

func discoveryDirectory(page catalogPage, kind string) catalogPage {
	page = musicEmpty(page)
	page.musicBrowse = &musicbrowse.Layout{}
	if len(page.entries) > 0 {
		page.musicBrowse.Shelves = []musicbrowse.Shelf{{Start: 0, End: len(page.entries), Columns: 3, Directory: kind}}
	}
	return page
}

func (m musicScreen) discoveryDetail(
	ctx context.Context,
	title, kind string,
	fetchAlbums func(context.Context) ([]api.Album, error),
	fetchTracks func(context.Context) ([]api.Track, error),
) (catalogPage, error) {
	var albums []api.Album
	var tracks []api.Track
	var albumsErr, tracksErr error
	var group sync.WaitGroup
	group.Go(func() { albums, albumsErr = fetchAlbums(ctx) })
	group.Go(func() { tracks, tracksErr = fetchTracks(ctx) })
	group.Wait()
	if albumsErr != nil {
		return catalogPage{}, albumsErr
	}
	if tracksErr != nil {
		return catalogPage{}, tracksErr
	}
	info := &musicdiscovery.Info{Title: title, Kind: kind, Summary: discoverySummary(len(albums), len(tracks))}
	layout := &musicbrowse.Layout{Discovery: info}
	page := catalogPage{title: title, musicBrowse: layout}
	for _, album := range albums {
		if album.Cover != "" {
			page.musicAlbumArt = m.cover(album.ID, catalogEntry{})
			page.musicAlbumArt.artPreview = image.Pt(theme.MusicBrowseCoverHeight, theme.MusicBrowseCoverHeight)
			info.ArtKey = page.musicAlbumArt.artID
			break
		}
	}
	ids := trackIDs(tracks)
	if len(ids) > 0 {
		page.entries = m.collectionActions(ids)
		layout.Nav = len(page.entries)
	}
	if len(albums) > 0 {
		start := len(page.entries)
		for _, album := range albums {
			page.entries = append(page.entries, m.albumLink(album))
		}
		layout.Shelves = append(layout.Shelves, musicbrowse.Shelf{
			Title: "Albums", Start: start, End: len(page.entries), Columns: 3, RowsPerColumn: 1,
		})
	}
	if len(tracks) > 0 {
		start := len(page.entries)
		for i, track := range tracks {
			page.entries = append(page.entries, m.trackLink(track, ids, i))
		}
		layout.Shelves = append(layout.Shelves, musicbrowse.Shelf{
			Title: "Tracks", Start: start, End: len(page.entries), Columns: 1,
		})
	}
	return musicEmpty(page), nil
}

func discoverySummary(albums, tracks int) string {
	albumLabel, trackLabel := "albums", "tracks"
	if albums == 1 {
		albumLabel = "album"
	}
	if tracks == 1 {
		trackLabel = "track"
	}
	return fmt.Sprintf("%d %s · %d %s", albums, albumLabel, tracks, trackLabel)
}
