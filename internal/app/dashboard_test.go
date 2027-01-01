package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
)

func TestDashboardFilms(t *testing.T) {
	var state atomic.Int32
	const itemPage = `{"Items":[{"Id":"episode","Type":"Episode","Name":"An episode","IndexNumber":2,"ParentIndexNumber":1,"RunTimeTicks":12000000000,"UserData":{"PlaybackPositionTicks":3000000000}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Items/episode" {
			fmt.Fprint(w, `{"Id":"episode","Type":"Episode","UserData":{"PlaybackPositionTicks":700000000}}`)
			return
		}
		if r.URL.Path != "/UserItems/Resume" || r.URL.Query().Get("limit") != "5" {
			t.Errorf("unexpected resume request %s", r.URL)
		}
		switch state.Load() {
		case 1:
			fmt.Fprint(w, `{"Items":[]}`)
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			fmt.Fprint(w, itemPage)
		}
	}))
	defer server.Close()
	client, err := jellyfin.New(server.URL, "dashboard-test", "test")
	if err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(t.TempDir(), "jellyfin.json")
	films := newFilms(FilmsOptions{Provider: &jellyfin.Provider{Client: client, SessionPath: session}})
	ctx := context.Background()
	if got := films.dashboard(ctx, dashboardFilms{}); got.library != homecards.SignIn {
		t.Fatalf("dashboard without a session has state %v", got.library)
	}
	if err := jellyfin.StoreSession(session, jellyfin.Session{Server: server.URL, DeviceID: "dashboard-test", UserID: "user", Token: "token"}); err != nil {
		t.Fatal(err)
	}
	got := films.dashboard(ctx, dashboardFilms{})
	if got.library != homecards.Connected || len(got.items) != 1 || len(got.play) != 1 {
		t.Fatalf("dashboard resume result %+v", got)
	}
	if row := got.items[0]; row.Title != "An episode" || row.Detail != "Season 1, episode 2" || row.Meta != row.Detail || row.Left != "15 minutes left" || row.Progress != 0.25 {
		t.Fatalf("dashboard resume card %+v", row)
	}
	films.recordPlayback("episode")
	got = films.dashboard(ctx, got)
	if len(got.items) != 1 || got.items[0].Left != "19 minutes left" || got.items[0].Progress >= 0.1 {
		t.Fatalf("dashboard should use the current title position while its shelf is stale: %+v", got.items)
	}
	state.Store(1)
	if got := films.dashboard(ctx, got); got.library != homecards.Connected || len(got.items) != 0 {
		t.Fatalf("dashboard empty result %+v", got)
	}
	state.Store(2)
	if got := films.dashboard(ctx, got); got.library != homecards.Disconnected {
		t.Fatalf("dashboard unavailable result %+v", got)
	}
}

func TestDashboardFocusFollowsVisibleRows(t *testing.T) {
	content := homecards.Content{
		Library: homecards.Connected,
		Music:   homecards.Music{Title: "Track"},
		Resume:  []homecards.Resume{{Title: "Film"}, {Title: "Episode"}},
	}
	focus := home.Films
	for _, move := range []struct {
		key  input.Kind
		want int
	}{
		{input.Up, home.Films},
		{input.Right, home.Music},
		{input.Right, home.Games},
		{input.Right, home.Settings},
		{input.Right, homecards.NowPlaying},
		{input.Right, homecards.NowPlaying},
		{input.Down, homecards.FirstResume},
		{input.Right, homecards.FirstResume + 1},
		{input.Right, homecards.FirstResume + 1},
		{input.Up, homecards.NowPlaying},
		{input.Left, home.Settings},
	} {
		focus = content.Move(focus, move.key)
		if focus != move.want {
			t.Fatalf("move %v focused %d, want %d", move.key, focus, move.want)
		}
		if focus < homecards.FirstResume {
			content.Button = focus
		}
	}
	content.Music = homecards.Music{}
	content.Resume = nil
	content.Library = homecards.Disconnected
	if got := content.Move(home.Films, input.Down); got != homecards.FirstResume {
		t.Fatalf("move to retry focused %v", got)
	}
	if got := content.ClampFocus(homecards.NowPlaying); got != home.Music {
		t.Fatalf("hidden music row left focus on %v", got)
	}
}

// The focus goes to the first title when it arrives before any key.
func TestRunFocusesTheFirstTitle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Items":[{"Id":"film","Type":"Movie","Name":"A film","RunTimeTicks":12000000000,"UserData":{"PlaybackPositionTicks":3000000000}}]}`)
	}))
	defer server.Close()
	client, err := jellyfin.New(server.URL, "dashboard-test", "test")
	if err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(t.TempDir(), "jellyfin.json")
	if err := jellyfin.StoreSession(session, jellyfin.Session{Server: server.URL, DeviceID: "dashboard-test", UserID: "user", Token: "token"}); err != nil {
		t.Fatal(err)
	}
	films := newFilms(FilmsOptions{Provider: &jellyfin.Provider{Client: client, SessionPath: session}})
	now := func() time.Time { return time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC) }
	sections := home.Sections(home.Build{})
	launcher, err := homecards.New(sections)
	if err != nil {
		t.Fatal(err)
	}
	loaded := films.dashboard(t.Context(), dashboardFilms{})
	want := image.NewRGBA(display.Bounds())
	launcher.Draw(want, homecards.Content{Library: loaded.library, Resume: loaded.items, Service: films.Provider.Name()},
		homecards.FirstResume, now(), false)
	screen := imagedisplay.New()
	actions := make(chan input.Action)
	done := make(chan error, 1)
	go func() {
		done <- run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{},
			dashboardSources{films: films}, settingsPages(sections, Options{}), nil, nil, nil)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !bytes.Equal(screen.Snapshot(display.Bounds()).Pix, want.Pix) {
		if time.Now().After(deadline) {
			t.Fatal("the focus did not move to the first title")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
