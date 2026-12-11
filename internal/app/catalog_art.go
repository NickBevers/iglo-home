package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"slices"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

type artResult struct {
	entry catalogEntry
	data  []byte
}

type catalogArt struct {
	cache   *artwork.Cache
	keys    []string
	gallery bool
	thumbs  map[string]image.Image
	poster  image.Image
	cancel  context.CancelFunc
	ready   <-chan artResult
}

const coverLimit = 2 << 20

var errCoverMiss = errors.New("cover not cached")

func (a *catalogArt) reset() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.keys, a.thumbs, a.poster, a.ready = nil, nil, nil, nil
}

func (a *catalogArt) sync(ctx context.Context, route *catalogRoute) {
	a.poster = nil
	if len(route.page.entries) == 0 {
		a.reset()
		return
	}
	focused := route.page.entries[route.focus]
	gallery := route.page.gallery != nil
	if focused.art != nil && !gallery {
		a.poster = a.load(focused.artID, mediaArtSize(focused), nil)
	}
	first := browser.FirstVisible(len(route.page.entries), route.focus)
	end := min(first+theme.BrowserRows, len(route.page.entries))
	if gallery {
		first, end = route.page.gallery.Visible(len(route.page.entries), route.focus)
	}
	entries := route.page.entries[first:end]
	keys := make([]string, len(entries))
	for i, entry := range entries {
		keys[i] = entry.artID
	}
	if a.gallery == gallery && slices.Equal(a.keys, keys) {
		return
	}
	poster := a.poster
	a.reset()
	a.poster = poster
	a.keys = keys
	a.gallery = gallery
	a.thumbs = make(map[string]image.Image, len(entries))
	var jobs []catalogEntry
	seen := make(map[string]bool, len(entries))
	candidates := entries
	if !gallery || route.focus >= first {
		candidates = append([]catalogEntry{focused}, entries...)
	}
	for _, entry := range candidates {
		if entry.art == nil || seen[entry.artID] {
			continue
		}
		seen[entry.artID] = true
		thumb := a.load(entry.artID, thumbnailSize(entry, gallery), nil)
		if thumb != nil {
			a.thumbs[entry.artID] = thumb
		} else {
			jobs = append(jobs, entry)
		}
	}
	if len(jobs) == 0 {
		return
	}
	ctx, a.cancel = context.WithCancel(ctx)
	results := make(chan artResult)
	a.ready = results
	go func() {
		defer close(results)
		for _, entry := range jobs {
			result := artResult{entry: entry, data: readArt(ctx, entry)}
			select {
			case <-ctx.Done():
				return
			case results <- result:
			}
		}
	}()
}

func (a *catalogArt) receive(result artResult, route *catalogRoute) bool {
	entry := result.entry
	if len(result.data) == 0 {
		return false
	}
	thumbnail := a.load(entry.artID, thumbnailSize(entry, a.gallery), result.data)
	if thumbnail == nil {
		return false
	}
	a.thumbs[entry.artID] = thumbnail
	if !a.gallery && selectedArt(route) == entry.artID {
		a.poster = a.load(entry.artID, mediaArtSize(entry), result.data)
	}
	return true
}

func (a *catalogArt) load(id string, size image.Point, data []byte) image.Image {
	img, _ := a.cache.Get(id, size, func() (io.ReadCloser, error) {
		if len(data) == 0 {
			return nil, errCoverMiss
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	})
	return img
}

func readArt(ctx context.Context, entry catalogEntry) []byte {
	file, err := entry.art(ctx)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, coverLimit+1))
	if err != nil || len(data) > coverLimit {
		return nil
	}
	return data
}

func thumbnailSize(entry catalogEntry, gallery bool) image.Point {
	size := mediaArtSize(entry)
	maxWidth, maxHeight := theme.BrowserThumbWidth, theme.BrowserThumbHeight
	if gallery {
		maxWidth, maxHeight = theme.FilmTileWidth-2*theme.FilmTileInset, theme.FilmPosterHeight
	}
	width := min(maxWidth, maxHeight*size.X/size.Y)
	return image.Pt(width, width*size.Y/size.X)
}
