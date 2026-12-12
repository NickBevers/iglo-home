package iglovideo

import (
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/NickBevers/iglo-home/internal/video"
)

func TestDetailVerdictCache(t *testing.T) {
	service := newService(t)
	var requests atomic.Int32
	service.handle("POST /api/v1/items/it_film/playback-info", func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, `{"media_revision":"mr_1","playable":{"ok":true},"play_session_id":"ps_original","stream_url":"/api/v1/streams/ps_original"}`)
		case 3:
			http.Error(w, "try again", http.StatusServiceUnavailable)
		default:
			fmt.Fprint(w, `{"media_revision":"mr_2","playable":{"ok":true},"play_session_id":"ps_new","stream_url":"/api/v1/streams/ps_new","media":{"video":{"codec":"h264","width":3840,"height":2160}}}`)
		}
	})
	client := service.signedIn(t)
	catalog := catalog{client: client, jellyfinFallback: true}
	ctx := t.Context()
	check := func(revision string, count int32, want error) {
		t.Helper()
		if err := catalog.CheckPlayable(ctx, "it_film", revision); !errors.Is(err, want) || requests.Load() != count {
			t.Fatalf("check %s: got %v after %d requests, want %v after %d", revision, err, requests.Load(), want, count)
		}
	}
	check("ir_1", 1, nil)
	check("ir_1", 1, nil)
	if _, err := catalog.Prepare(ctx, "it_film", video.Languages{}); !errors.Is(err, video.ErrUnplayable) || requests.Load() != 2 {
		t.Fatalf("play did not check the new media: %v", err)
	}
	check("ir_1", 2, video.ErrUnplayable)
	if err := catalog.CheckPlayable(ctx, "it_film", "ir_2"); err == nil || errors.Is(err, video.ErrUnplayable) || requests.Load() != 3 {
		t.Fatalf("expected a transient probe error after an item change: %v", err)
	}
	check("ir_2", 4, video.ErrUnplayable)
	check("ir_2", 4, video.ErrUnplayable)
	if got := client.cachedProbe(probeKey{"it_film", true}); got.mediaRevision != "mr_2" {
		t.Fatalf("cached media revision = %q", got.mediaRevision)
	}
}

func TestProbeCacheIsBounded(t *testing.T) {
	client := &Client{}
	for n := range probeLimit + 1 {
		client.rememberProbe(probeKey{fmt.Sprint(n), true}, "ir", PlaybackInfo{MediaRevision: "mr"}, nil)
	}
	if len(client.probes) != probeLimit || client.cachedProbe(probeKey{"0", true}).itemRevision != "" {
		t.Fatal("the oldest probe verdict was not evicted")
	}
}
