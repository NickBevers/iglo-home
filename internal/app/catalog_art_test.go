package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"sync/atomic"
	"testing"

	"github.com/NickBevers/iglo-home/internal/ui/artwork"
)

func TestCatalogueReopensWithCachedRevisionedArt(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	var opens atomic.Int32
	entry := catalogEntry{artID: "film:rev1", artStable: true, artSize: image.Pt(4, 4), art: func(context.Context) (io.ReadCloser, error) {
		opens.Add(1)
		return io.NopCloser(bytes.NewReader(encoded.Bytes())), nil
	}}
	cache := artwork.New(catalogArtBudget)
	reopen := func(entry catalogEntry) {
		t.Helper()
		art := catalogArt{cache: cache}
		route := &catalogRoute{page: catalogPage{entries: []catalogEntry{entry}}}
		art.sync(t.Context(), route)
		if art.ready != nil {
			for result := range art.ready {
				art.receive(result, route)
			}
		}
		if art.thumbs[entry.artID] == nil {
			t.Fatal("thumbnail did not load")
		}
		art.reset()
		cache.ClearPrefix(temporaryArtPrefix)
	}
	reopen(entry)
	reopen(entry)
	if got := opens.Load(); got != 1 {
		t.Fatalf("reopened catalogue fetched the same revision %d times", got)
	}
	entry.artID = "film:rev2"
	reopen(entry)
	if got := opens.Load(); got != 2 {
		t.Fatalf("changed revision counted %d fetches, want 2", got)
	}
	entry.artID, entry.artStable = "cover", false
	reopen(entry)
	reopen(entry)
	if got := opens.Load(); got != 4 {
		t.Fatalf("cover without a revision counted %d fetches in total, want 4", got)
	}
}
