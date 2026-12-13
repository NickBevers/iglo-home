package app

import (
	"context"
	"fmt"
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicalbum"
	"github.com/NickBevers/iglo-home/internal/ui/musicbrowse"
)

func (m musicScreen) albumDetail(id string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		album, err := m.client.Album(ctx, id)
		if err != nil {
			return catalogPage{}, err
		}
		summary := fmt.Sprintf("%d tracks", len(album.TrackList))
		if len(album.TrackList) == 1 {
			summary = "1 track"
		}
		if album.Year > 0 {
			summary = fmt.Sprintf("%d · %s", album.Year, summary)
		}
		info := &musicalbum.Info{Artist: album.Artist, Summary: summary}
		layout := &musicbrowse.Layout{Album: info}
		page := catalogPage{title: album.Name, musicBrowse: layout}
		if album.Cover != "" {
			page.musicAlbumArt = m.cover(id, catalogEntry{})
			page.musicAlbumArt.artPreview = image.Pt(theme.MusicAlbumCoverSize, theme.MusicAlbumCoverSize)
			info.ArtKey = page.musicAlbumArt.artID
		}
		if len(album.TrackList) == 0 {
			page.notice = "No tracks in this album."
			return page, nil
		}
		ids := trackIDs(album.TrackList)
		page.entries = m.collectionActions(ids)
		layout.Nav = len(page.entries)
		for index, track := range album.TrackList {
			row := m.trackLink(track, ids, index)
			row.artID, row.art = "", nil
			row.row.Title = fmt.Sprintf("%02d   %s", index+1, track.Title)
			row.row.Detail = ""
			if track.Artist != album.Artist {
				row.row.Detail = track.Artist
			}
			page.entries = append(page.entries, row)
		}
		layout.Shelves = []musicbrowse.Shelf{{Title: "Tracks", Start: layout.Nav, End: len(page.entries), Columns: 1}}
		return page, nil
	}
}
