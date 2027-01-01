package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/iglovideo"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

func igloFallbackCatalog(t *testing.T, fallback bool, handler http.HandlerFunc) video.Catalog {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	cert := server.Certificate()
	root := filepath.Join(dir, "root.pem")
	if err := os.WriteFile(root, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(dir, "session.json")
	client, err := iglovideo.New(iglovideo.Options{
		Address: server.Listener.Addr().String(), ServerName: cert.DNSNames[0],
		RootFile: root, RootSHA256: fmt.Sprintf("%x", sha256.Sum256(cert.Raw)), SessionPath: session,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := iglovideo.StoreSession(session, iglovideo.Session{Server: client.Server(), Token: "test-device"}); err != nil {
		t.Fatal(err)
	}
	catalog, err := (&iglovideo.Provider{Client: client, JellyfinFallback: fallback}).Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestFilmFallback(t *testing.T) {
	tests := []struct {
		name       string
		stream     string
		noMatch    bool
		disabled   bool
		updated    bool
		probeFails bool
		noResume   bool
		container  string
		episode    bool
		want       string
	}{
		{name: "negative service verdict", want: "fallback"},
		{name: "no match", noMatch: true, want: "unplayable"},
		{name: "disabled on service rejection", disabled: true, want: "unplayable"},
		{name: "playable after opening detail", updated: true, want: "direct"},
		{name: "Hi10P H.264", stream: `{"codec":"h264","profile":"High 10","bit_depth":10}`, want: "fallback"},
		{name: "High 10 profile without bit depth", stream: `{"codec":"h264","profile":"High 10","bit_depth":null}`, want: "fallback"},
		{name: "4K H.264 with dimensions", stream: `{"codec":"h264","profile":"High","bit_depth":8,"width":3840,"height":2160}`, want: "fallback"},
		{name: "only height exceeds the H.264 limit", stream: `{"codec":"h264","height":1200}`, want: "fallback"},
		{name: "codec outside the Pi profile", stream: `{"codec":"av1","bit_depth":8}`, want: "fallback"},
		{name: "10 bit HEVC", stream: `{"codec":"hevc","profile":"Main 10","bit_depth":10,"width":3840,"height":2160}`, want: "direct"},
		{name: "H.264 with padded 1080p dimensions", stream: `{"codec":"h264","profile":"High","bit_depth":8,"width":1920,"height":1088}`, want: "direct"},
		{name: "missing bit depth", stream: `{"codec":"h264","profile":"High","bit_depth":null}`, want: "direct"},
		{name: "missing video metadata", stream: "null", want: "direct"},
		{name: "disabled on device rejection", disabled: true, stream: `{"codec":"h264","bit_depth":10}`, want: "unplayable"},
		{name: "disabled on 4K H.264", disabled: true, stream: `{"codec":"h264","width":3840,"height":2160}`, want: "unplayable"},
		{name: "disabled outside the profile", disabled: true, container: "webm", stream: `{"codec":"vp9"}`, want: "direct"},
		{name: "fallback outside the container profile", container: "avi", stream: `{"codec":"h264","bit_depth":8}`, want: "fallback"},
		{name: "late fallback plays from beginning", noResume: true, probeFails: true, stream: `{"codec":"h264","bit_depth":10}`, want: "fallback"},
		{name: "late fallback uses the offered resume", probeFails: true, stream: `{"codec":"h264","bit_depth":10}`, want: "fallback"},
		{name: "episode fallback uses parent provider ID", episode: true, stream: `{"codec":"h264","bit_depth":10}`, want: "fallback"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reports := &reportLog{}
			var verdicts, lookups atomic.Int32
			client := igloFallbackCatalog(t, !tt.disabled, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer test-device" {
					t.Error("missing Iglo Video credential")
				}
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/items/it_film":
					if tt.episode {
						fmt.Fprint(w, `{"item":{"id":"it_film","revision":"ir_episode","kind":"episode","title":"Pilot","year":2024,"duration_ms":100000,"numbering":{"series_id":"it_series","series_title":"The Orchard","season_number":2,"episode_number":1},"provider_ids":{"tmdb":"12"}}}`)
						return
					}
					resume := 11000
					if tt.noResume {
						resume = 0
					}
					fmt.Fprintf(w, `{"item":{"id":"it_film","revision":"ir_film","kind":"film","title":"The Orchard","year":2024,"duration_ms":100000,"provider_ids":{"tmdb":"12"},"viewer":{"resume_ms":%d}}}`, resume)
				case "GET /api/v1/libraries":
					fmt.Fprint(w, `{"libraries":[]}`)
				case "GET /api/v1/items/it_series":
					if !tt.episode {
						t.Error("film requested a series")
					}
					fmt.Fprint(w, `{"item":{"id":"it_series","kind":"series","title":"The Orchard","provider_ids":{"tvdb":"123"}}}`)
				case "POST /api/v1/items/it_film/playback-info":
					probe := verdicts.Add(1)
					if tt.probeFails && probe == 1 {
						http.Error(w, "try again", http.StatusServiceUnavailable)
						return
					}
					if tt.stream != "" {
						container := tt.container
						if container == "" {
							container = "matroska"
						}
						fmt.Fprintf(w, `{"playable":{"ok":true},"media_revision":"mr_original","play_session_id":"ps_original","stream_url":"/api/v1/streams/ps_original","media":{"container":%q,"video":%s}}`, container, tt.stream)
					} else if tt.updated && probe > 1 {
						fmt.Fprint(w, `{"playable":{"ok":true},"play_session_id":"ps_original","stream_url":"/api/v1/streams/ps_original"}`)
					} else {
						fmt.Fprint(w, `{"playable":{"ok":false,"reason":"unsupported_video_codec"},"play_session_id":null,"stream_url":null}`)
					}
				case "POST /api/v1/items/it_film/progress":
					if tt.want != "direct" {
						t.Error("fallback sent progress to Iglo Video")
					}
					fmt.Fprint(w, `{"applied":true}`)
				case "POST /api/v1/items/it_film/watched":
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["event_id"] == "" {
						t.Error("invalid watched write")
					}
					reports.add("Iglo Video watched")
					fmt.Fprint(w, `{"viewer":{"watched":true}}`)
				default:
					t.Errorf("unexpected Iglo Video route %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			screen := jellyfinFilms(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /Items":
					lookups.Add(1)
					if tt.episode {
						query := r.URL.Query()
						if query.Get("includeItemTypes") == "Series" {
							fmt.Fprint(w, `{"Items":[{"Id":"orchard","Type":"Series","Name":"Different title","ProviderIds":{"Tvdb":"123"}}],"TotalRecordCount":1}`)
							return
						}
						if query.Get("includeItemTypes") != "Episode" || query.Get("parentId") != "orchard" || query.Get("parentIndexNumber") != "2" {
							t.Error("episode lookup did not use the matched series and season")
						}
						fmt.Fprint(w, `{"Items":[{"Id":"jf_film","Type":"Episode","ProviderIds":{"Tmdb":"12"},"UserData":{"PlaybackPositionTicks":400000000},"RunTimeTicks":1000000000}],"TotalRecordCount":1}`)
						return
					}
					if tt.noMatch {
						fmt.Fprint(w, `{"Items":[],"TotalRecordCount":0}`)
					} else {
						fmt.Fprint(w, `{"Items":[{"Id":"jf_film","Type":"Movie","Name":"Different title","ProviderIds":{"Tmdb":"12"},"UserData":{"PlaybackPositionTicks":400000000},"RunTimeTicks":1000000000}],"TotalRecordCount":1}`)
					}
				case "GET /Items/jf_film/Ancestors":
					fmt.Fprint(w, `[{"Id":"library","Name":"Movies","Type":"CollectionFolder"}]`)
				case "POST /Items/jf_film/PlaybackInfo":
					fmt.Fprint(w, `{"PlaySessionId":"play-1","MediaSources":[{"Id":"source","TranscodingUrl":"/Videos/jf_film/master.m3u8"}]}`)
				case "POST /Sessions/Playing", "POST /Sessions/Playing/Progress", "POST /Sessions/Playing/Stopped":
					var report struct{ ItemID, MediaSourceID, PlaySessionID, PlayMethod string }
					if err := json.NewDecoder(r.Body).Decode(&report); err != nil ||
						report.ItemID != "jf_film" || report.MediaSourceID != "source" || report.PlaySessionID != "play-1" || report.PlayMethod != "Transcode" {
						t.Error("invalid Jellyfin playback report")
					}
					reports.add(r.URL.Path)
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected Jellyfin route %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			})
			fallback := &FilmsFallback{Provider: screen.Provider}
			if !tt.disabled {
				screen.Fallback = fallback
			}
			player := &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{
				func(_ context.Context, notify func(mpv.Event)) error {
					notify(at(91))
					return nil
				},
			}}
			screen.Player = player
			page, err := screen.detail(client, video.Item{ID: "it_film"}, nil, 0)(t.Context())
			if err != nil || len(page.entries) == 0 {
				t.Fatalf("load detail: %v", err)
			}
			row := page.entries[0].row
			err = page.entries[0].play(t.Context(), nil, nil)
			switch tt.want {
			case "unplayable":
				if !errors.Is(err, video.ErrUnplayable) || row.Detail != "" || len(player.requests) != 0 || len(reports.lines()) != 0 {
					t.Fatalf("expected the original unplayable result, got %v", err)
				}
				if tt.noMatch && page.notice != err.Error() {
					t.Fatalf("detail notice = %q, want %q", page.notice, err.Error())
				}
				if tt.disabled && (lookups.Load() != 0 || verdicts.Load() != 1) {
					t.Fatal("disabled fallback made a lookup or a detail probe")
				}
				if tt.stream != "" && err.Error() != "This TV can't play this file directly." {
					t.Fatalf("unexpected device rejection message %q", err)
				}
			case "direct":
				if err != nil || len(player.requests) != 1 || player.requests[0].Start != 11*time.Second ||
					!strings.HasSuffix(player.requests[0].Source, "/streams/ps_original") || len(reports.lines()) != 0 {
					t.Fatalf("expected direct playback, got %v with reports %v", err, reports.lines())
				}
				if !tt.updated && lookups.Load() != 0 {
					t.Fatal("a playable title queried Jellyfin")
				}
			case "fallback":
				// The page shows the position of the source that it knows of.
				label, hint, offset := "Resume", "Plays through Jellyfin", 40*time.Second
				shown := offset
				if tt.probeFails {
					hint, shown = "", 11*time.Second
				}
				if tt.noResume {
					label, offset, shown = "Play", 0, 0
				}
				if got := page.detail.Progress; math.Abs(got-shown.Seconds()/100) > .001 || (shown == 0) != (page.detail.Left == "") {
					t.Fatalf("shown progress %v, %q, want %s", got, page.detail.Left, shown)
				}
				if err != nil || row.Title != label || row.Detail != hint ||
					len(player.requests) != 1 || player.requests[0].Start != offset ||
					!strings.HasSuffix(player.requests[0].Source, "/Videos/jf_film/master.m3u8") {
					t.Fatalf("expected a Jellyfin resume, got row %+v and error %v", row, err)
				}
				equalLines(t, reports.lines(), []string{"/Sessions/Playing", "/Sessions/Playing/Stopped", "Iglo Video watched"})
			}
		})
	}
}

func TestFallbackWatchedRule(t *testing.T) {
	tests := []struct {
		name string
		from int
		to   int
		kind video.ReportKind
		end  video.Outcome
		want bool
	}{
		{"forward crossing", 340, 361, video.Progress, "", true},
		{"seek", 340, 361, video.Seek, "", false},
		{"resume above threshold", 361, 390, video.Progress, "", false},
		{"play above threshold", 361, 391, video.Progress, "", true},
		{"failed stop", 340, 361, video.Stop, video.Failed, false},
		{"natural end", 340, 350, video.Stop, video.Ended, true},
		{"stop while loading", -1, 361, video.Stop, video.Stopped, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := &reportLog{}
			marks := 0
			p := &fallbackPlayback{
				Playback: &fakePlayback{session: "jellyfin", log: log},
				duration: 400 * time.Second,
				watch:    &fallbackWatch{mark: func(context.Context) error { marks++; return nil }},
			}
			if tt.from >= 0 {
				_ = p.Report(t.Context(), video.Report{Kind: video.Start, Position: time.Duration(tt.from) * time.Second})
			}
			_ = p.Report(t.Context(), video.Report{Kind: tt.kind, Position: time.Duration(tt.to) * time.Second, Outcome: tt.end})
			if got := log.lines(); (marks == 1) != tt.want || len(got) == 0 || !strings.Contains(got[len(got)-1], " "+string(tt.kind)+" ") {
				t.Fatalf("got %d watched writes and reports %v", marks, log.lines())
			}
		})
	}
}

type watchSource struct {
	fallbackSource
	markers int
	writes  int
}

func (s *watchSource) WatchMarker(string) func(context.Context) error {
	s.markers++
	return func(context.Context) error {
		s.writes++
		return nil
	}
}

type reopeningFallback struct {
	*playbackCatalog
}

func (c reopeningFallback) Match(context.Context, video.Item, video.Item) (video.Item, error) {
	return video.Item{}, nil
}

func TestFallbackReopenKeepsWatchedMarker(t *testing.T) {
	log := &reportLog{}
	client := reopeningFallback{&playbackCatalog{sessions: []*fakePlayback{
		{session: "first", log: log, refuse: video.Pause},
		{session: "second", log: log},
	}}}
	source := &watchSource{}
	screen := newFilms(FilmsOptions{
		Fallback: &FilmsFallback{},
		Player: &fakePlayer{script: []func(context.Context, func(mpv.Event)) error{
			func(ctx context.Context, notify func(mpv.Event)) error {
				notify(at(91))
				notify(paused(true))
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(2 * time.Second):
					return errors.New("playback was not restarted")
				}
			},
			func(_ context.Context, notify func(mpv.Event)) error {
				notify(mpv.Event{Kind: mpv.EndFile, Reason: "eof"})
				return nil
			},
		}},
	})
	item := video.Item{ID: "it_film", Duration: 100 * time.Second}
	title := &fallbackTitle{client: client, item: video.Item{ID: "jf_film"}}
	if err := screen.playFallback(t.Context(), source, item, title, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	if client.prepared != 2 || source.markers != 1 || source.writes != 1 {
		t.Fatalf("sessions = %d, markers = %d, writes = %d", client.prepared, source.markers, source.writes)
	}
}
