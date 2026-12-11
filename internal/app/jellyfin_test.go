package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-home/internal/video"
)

func jellyfinFilms(t *testing.T, handler http.HandlerFunc) *films {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := jellyfin.New(server.URL, "regression-test", "test")
	if err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(t.TempDir(), "jellyfin.json")
	if err := jellyfin.StoreSession(session, jellyfin.Session{Server: server.URL, DeviceID: "regression-test", UserID: "user", Token: "token"}); err != nil {
		t.Fatal(err)
	}
	return newFilms(FilmsOptions{Provider: &jellyfin.Provider{Client: client, SessionPath: session}})
}

// A Jellyfin 401 on the resume list asks to sign in on the dashboard, as
// on origin/main, and a catalogue page still shows Jellyfin's error.
func TestJellyfinUnauthorizedDashboardAsksToSignIn(t *testing.T) {
	films := jellyfinFilms(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	if got := films.dashboard(context.Background(), dashboardFilms{}); got.library != homecards.SignIn {
		t.Fatalf("dashboard after a 401 has state %v", got.library)
	}
	catalog, _ := films.Provider.Catalog(context.Background())
	_, err := catalog.ContinueWatching(context.Background(), "", 10)
	if err == nil || err.Error() != "Jellyfin returned HTTP 401" || !video.SignedOut(err) {
		t.Fatalf("resume error %v", err)
	}
}

// An empty Primary tag still loads the 640 by 600 primary on the
// dashboard, and an empty backdrop tag still asks for the backdrop.
func TestJellyfinEmptyImageTags(t *testing.T) {
	var mu sync.Mutex
	var images []string
	films := jellyfinFilms(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/UserItems/Resume":
			fmt.Fprint(w, `{"Items":[{"Id":"film","Type":"Movie","Name":"A film","ImageTags":{"Primary":""},"BackdropImageTags":[""],"UserData":{"PlaybackPositionTicks":3000000000}}]}`)
		default:
			mu.Lock()
			images = append(images, r.URL.Path+"?"+r.URL.Query().Get("maxWidth")+"x"+r.URL.Query().Get("maxHeight"))
			mu.Unlock()
			http.NotFound(w, r)
		}
	})
	got := films.dashboard(context.Background(), dashboardFilms{})
	if got.library != homecards.Connected || len(got.items) != 1 {
		t.Fatalf("dashboard %+v", got)
	}
	want := "[/Items/film/Images/Backdrop/0?640x360 /Items/film/Images/Primary?640x600]"
	if fmt.Sprint(images) != want {
		t.Fatalf("image requests %v", images)
	}
	routes := filmRoutes{films: films, client: fakeCatalog{&fakeProvider{}}}
	item := video.Item{ID: "film", Kind: video.Film, Title: "A film", HasBackdrop: true}
	entry := routes.films.items(routes.client, "", "", video.Page{Items: []video.Item{item}}).entries[0]
	if entry.art != nil {
		t.Fatal("a catalogue card loaded art without a primary tag")
	}
	routes.client = backdropCatalog{fakeCatalog{&fakeProvider{}}, item}
	page := routes.landing(context.Background())
	landing := page.entries[page.gallery.Navigation]
	if landing.art == nil || landing.artID != "film:backdrop:" || landing.artSize.X != 640 || landing.artSize.Y != 360 {
		t.Fatalf("landing card %+v", landing)
	}
}

type backdropCatalog struct {
	fakeCatalog
	item video.Item
}

func (c backdropCatalog) ContinueWatching(context.Context, string, int) (video.Page, error) {
	return video.Page{Items: []video.Item{c.item}}, nil
}

// A seek while paused can send its position before it lands, and no later
// position follows. Samples carry on with the paused position.
func TestPausedSeekKeepsSampling(t *testing.T) {
	log := &reportLog{}
	reports := newPlayReport(&fakePlayback{session: "ps_1", log: log}, 0, nil)
	reports.observe(mpv.Event{Kind: mpv.PlaybackStarted})
	reports.observe(at(10))
	reports.observe(paused(true))
	reports.observe(mpv.Event{Kind: mpv.Seek})
	reports.observe(at(600))
	reports.observe(mpv.Event{Kind: mpv.SeekLanded})
	reports.sample()
	reports.sample()
	// The other order: the seek lands, and the next tick comes before any
	// new position.
	reports.observe(mpv.Event{Kind: mpv.Seek})
	reports.observe(mpv.Event{Kind: mpv.SeekLanded})
	reports.sample()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	reports.send(ctx)
	equalLines(t, log.lines(), []string{
		"ps_1 pause 10s paused",
		"ps_1 seek 10m0s paused",
		"ps_1 progress 10m0s paused",
		"ps_1 progress 10m0s paused",
		"ps_1 seek 10m0s paused",
		"ps_1 progress 10m0s paused",
	})
}
