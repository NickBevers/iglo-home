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
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
)

type artResult struct {
	entry catalogEntry
	data  []byte
	faded *image.RGBA // of a backdrop
}

type catalogArt struct {
	cache       *artwork.Cache
	keys        []string
	gallery     bool
	box         image.Point // room for artwork on a card of a list
	musicBrowse bool
	detail      bool
	thumbs      map[string]image.Image
	poster      image.Image
	cancel      context.CancelFunc
	ready       <-chan artResult
	// The last faded backdrop stays over reset, so that a new season of the
	// same series does not lose it. It is too large for the cache.
	backdropID string
	backdrop   *image.RGBA
}

const (
	coverLimit         = 2 << 20
	catalogArtBudget   = 12 << 20
	temporaryArtPrefix = "temporary:"
)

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
	// A page with another backdrop, or none, lets go of the old one. The page
	// that loads in between has neither, so a new season keeps it.
	if route.page.detail != nil && a.backdropID != route.page.detailArt[1].artID ||
		route.page.gallery != nil && route.page.gallery.Series != nil && a.backdropID != route.page.filmSeriesBackdrop.artID {
		a.backdropID, a.backdrop = "", nil
	}
	if route.page.gameHome != nil {
		a.reset()
		return
	}
	album := route.page.musicAlbumArt
	var focused catalogEntry
	if len(route.page.entries) > 0 {
		focused = route.page.entries[route.focus]
	} else if album.art == nil && route.page.filmSeriesArt.art == nil && route.page.filmSeriesBackdrop.art == nil {
		a.reset()
		return
	}
	musicBrowse := route.page.musicBrowse != nil
	gallery := route.page.gallery != nil || musicBrowse || route.search != nil
	detail := route.page.detail != nil
	if detail {
		focused = route.page.detailArt[0]
	}
	if focused.art != nil && !gallery {
		a.poster = a.load(focused, mediaArtSize(focused), nil)
	}
	first := browser.FirstVisible(route.first, len(route.page.entries), route.focus)
	end := min(first+theme.BrowserRows, len(route.page.entries))
	if layout := route.page.gallery; layout != nil {
		first, end = layout.Visible(len(route.page.entries), route.focus)
	} else if layout := route.page.musicBrowse; layout != nil {
		first, end = layout.Visible(len(route.page.entries), route.focus)
	}
	if route.search != nil {
		first, end = route.search.layout.Visible(route.focus)
	}
	var box image.Point
	if route.page.listed() && route.search == nil {
		box = route.page.gallery.ArtBox()
	}
	entries := route.page.entries[first:end]
	if detail {
		entries = route.page.detailArt[:]
	}
	if album.art != nil {
		entries = append([]catalogEntry{album}, entries...)
	}
	for _, picture := range []catalogEntry{route.page.filmSeriesBackdrop, route.page.filmSeriesArt} {
		if picture.art != nil {
			entries = append([]catalogEntry{picture}, entries...)
		}
	}
	keys := make([]string, len(entries))
	for i, entry := range entries {
		keys[i] = entry.artID
	}
	if a.box == box && a.gallery == gallery && a.musicBrowse == musicBrowse && a.detail == detail && slices.Equal(a.keys, keys) {
		return
	}
	poster, previous := a.poster, a.thumbs
	a.reset()
	a.poster = poster
	a.keys, a.box = keys, box
	a.gallery, a.musicBrowse, a.detail = gallery, musicBrowse, detail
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
		if entry.veil != (filmpage.Veil{}) {
			if entry.artID == a.backdropID {
				a.thumbs[entry.artID] = a.backdrop
			} else {
				jobs = append([]catalogEntry{entry}, jobs...) // the page waits for it
			}
			continue
		}
		size := a.previewSize(entry)
		thumb := previous[entry.artID]
		if thumb == nil || thumb.Bounds().Size() != size {
			thumb = a.load(entry, size, nil)
		}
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
			if entry.veil != (filmpage.Veil{}) {
				if source, err := artwork.Decode(bytes.NewReader(result.data)); err == nil && ctx.Err() == nil {
					result.faded = filmpage.Fade(ctx, source, entry.veil)
				}
			}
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
	if entry.veil != (filmpage.Veil{}) {
		if result.faded == nil {
			return false
		}
		a.backdropID, a.backdrop = entry.artID, result.faded
		a.thumbs[entry.artID] = result.faded
		return true
	}
	thumbnail := a.load(entry, a.previewSize(entry), result.data)
	if thumbnail == nil {
		return false
	}
	a.thumbs[entry.artID] = thumbnail
	if !a.gallery && selectedArt(route) == entry.artID {
		a.poster = a.load(entry, mediaArtSize(entry), result.data)
	}
	return true
}

func (a *catalogArt) load(entry catalogEntry, size image.Point, data []byte) image.Image {
	key := "revision:" + entry.artID
	if !entry.artStable {
		key = temporaryArtPrefix + entry.artID
	}
	get := a.cache.Get
	if entry.artContain {
		get = a.cache.GetContained
	}
	img, _ := get(key, size, func() (io.ReadCloser, error) {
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

func (a *catalogArt) previewSize(entry catalogEntry) image.Point {
	if entry.artPreview.X > 0 {
		return entry.artPreview
	}
	if a.detail {
		return mediaArtSize(entry)
	}
	if a.musicBrowse && entry.artSize.X == entry.artSize.Y {
		return image.Pt(theme.MusicBrowseCoverHeight, theme.MusicBrowseCoverHeight)
	}
	if a.box != (image.Point{}) {
		return fitted(mediaArtSize(entry), a.box)
	}
	return thumbnailSize(entry, a.gallery)
}

func thumbnailSize(entry catalogEntry, gallery bool) image.Point {
	size := mediaArtSize(entry)
	maxWidth, maxHeight := theme.BrowserThumbWidth, theme.BrowserThumbHeight
	if gallery {
		maxWidth, maxHeight = theme.FilmTileWidth-2*theme.FilmTileInset, theme.FilmPosterHeight
	}
	return fitted(size, image.Pt(maxWidth, maxHeight))
}

// fitted keeps the shape of size within the box.
func fitted(size, box image.Point) image.Point {
	width := min(box.X, box.Y*size.X/size.Y)
	return image.Pt(width, width*size.Y/size.X)
}
