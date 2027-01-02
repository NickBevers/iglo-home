package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-music/api"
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

func TestHomeFocusMovesOnceForEachWish(t *testing.T) {
	focus := homeFocus{wanted: true}
	if focus.arrives(0, 0) || focus.arrives(2, 1) {
		t.Fatal("the focus moved without titles, or under a waiting key")
	}
	if !focus.arrives(2, 0) || focus.arrives(2, 0) {
		t.Fatal("the focus did not move exactly once")
	}
	focus.moved = time.Unix(10, 0)
	if !focus.early(input.Action{Kind: input.OK, At: time.Unix(9, 0)}) {
		t.Fatal("an OK from before the move still acts")
	}
	if focus.early(input.Action{Kind: input.OK, At: time.Unix(11, 0)}) || focus.early(input.Action{Kind: input.OK}) {
		t.Fatal("a later OK was dropped")
	}
}

// twoLists is a library with one list in its first answer and another after it.
func twoLists(t *testing.T, first, then []string) *films {
	t.Helper()
	var asked atomic.Bool
	return answering(t, func(w http.ResponseWriter, _ *http.Request) {
		names := first
		if asked.Swap(true) {
			names = then
		}
		items := make([]string, len(names))
		for i, name := range names {
			items[i] = fmt.Sprintf(`{"Id":%q,"Type":"Movie","Name":%q,"RunTimeTicks":12000000000,"UserData":{"PlaybackPositionTicks":3000000000}}`, name, name)
		}
		fmt.Fprintf(w, `{"Items":[%s]}`, strings.Join(items, ","))
	})
}

func answering(t *testing.T, answer http.HandlerFunc) *films {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	client, err := jellyfin.New(server.URL, "dashboard-test", "test")
	if err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(t.TempDir(), "jellyfin.json")
	if err := jellyfin.StoreSession(session, jellyfin.Session{Server: server.URL, DeviceID: "dashboard-test", UserID: "user", Token: "token"}); err != nil {
		t.Fatal(err)
	}
	return newFilms(FilmsOptions{Provider: &jellyfin.Provider{Client: client, SessionPath: session}})
}

// The refresh after a title that does not play keeps the notice.
func TestNoticeStaysOverARefresh(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC) }
	sections := home.Sections(home.Build{})
	launcher, err := homecards.New(sections)
	if err != nil {
		t.Fatal(err)
	}
	shell, err := home.New(sections)
	if err != nil {
		t.Fatal(err)
	}
	films := twoLists(t, []string{"A film"}, nil)
	want := image.NewRGBA(display.Bounds())
	launcher.Draw(want, homecards.Content{Library: homecards.Connected, Service: films.Provider.Name()}, home.Films, now(), false)
	shell.DrawNotice(want, "Could not resume this title.")
	screen := imagedisplay.New()
	actions := make(chan input.Action, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{},
			dashboardSources{films: films}, settingsPages(sections, Options{}), nil, nil, nil)
	}()
	waitFor(t, "the first title", func() bool {
		return screen.Snapshot(display.Bounds()).RGBAAt(theme.Left+20, theme.HomeTileTop-8) == theme.Focus
	})
	actions <- input.Action{Kind: input.OK, At: time.Now()}
	waitFor(t, "the notice over the new list", func() bool { return bytes.Equal(screen.Snapshot(display.Bounds()).Pix, want.Pix) })
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStoppedTrackHasNoButton(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(api.PlayerState{State: api.Stopped, Track: &api.Track{Title: "Paper Boats"}})
	}))
	defer server.Close()
	client, err := music.New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := loadDashboardMusic(t.Context(), client); got != (homecards.Music{}) {
		t.Fatalf("a stopped track shows %+v", got)
	}
}

func TestHomeLeadsToTheFirstTitleOfTheFreshList(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC) }
	sections := home.Sections(home.Build{})
	launcher, err := homecards.New(sections)
	if err != nil {
		t.Fatal(err)
	}
	films := twoLists(t, []string{"Old"}, []string{"New", "Old"})
	want := image.NewRGBA(display.Bounds())
	launcher.Draw(want, homecards.Content{Library: homecards.Connected, Service: films.Provider.Name(), Resume: []homecards.Resume{
		{ID: "New", Title: "New", Meta: "Film", Detail: "15 min left", Left: "15 minutes left", Progress: .25},
		{ID: "Old", Title: "Old", Meta: "Film", Detail: "15 min left", Left: "15 minutes left", Progress: .25},
	}}, homecards.FirstResume, now(), false)
	screen := imagedisplay.New()
	actions := make(chan input.Action, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{},
			dashboardSources{films: films}, settingsPages(sections, Options{}), nil, nil, nil)
	}()
	waitFor(t, "the first title", func() bool {
		return screen.Snapshot(display.Bounds()).RGBAAt(theme.Left+20, theme.HomeTileTop-8) == theme.Focus
	})
	actions <- input.Action{Kind: input.Home}
	waitFor(t, "the new first title", func() bool { return bytes.Equal(screen.Snapshot(display.Bounds()).Pix, want.Pix) })
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func homeRun(t *testing.T, films *films) (*imagedisplay.Display, chan input.Action, func()) {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC) }
	sections := home.Sections(home.Build{})
	screen, actions, done := imagedisplay.New(), make(chan input.Action), make(chan error, 1)
	go func() {
		done <- run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{},
			dashboardSources{films: films}, settingsPages(sections, Options{}), nil, nil, nil)
	}()
	return screen, actions, func() {
		t.Helper()
		close(actions)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func firstTitleHasFocus(screen *imagedisplay.Display) bool {
	return screen.Snapshot(display.Bounds()).RGBAAt(theme.Left+20, theme.HomeTileTop-8) == theme.Focus
}

// A second press on Retry can wait while the titles come in.
func TestOldOKDoesNotResumeTheTitleThatReplacedRetry(t *testing.T) {
	var asked atomic.Int32
	films := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, `{"Items":[{"Id":"a","Type":"Movie","Name":"A film","RunTimeTicks":12000000000,"UserData":{"PlaybackPositionTicks":3000000000}}]}`)
	})
	screen, actions, stop := homeRun(t, films)
	card := image.Pt(theme.Right-theme.HomeCardInset-20, theme.HomeTileTop+theme.HomeTileHeight/2)
	pressed := time.Now()
	waitFor(t, "the focus on Retry", func() bool {
		if screen.Snapshot(display.Bounds()).RGBAAt(card.X, card.Y) == theme.Focus {
			return true
		}
		actions <- input.Action{Kind: input.Down, At: pressed}
		return false
	})
	actions <- input.Action{Kind: input.OK, At: pressed}
	waitFor(t, "the title", func() bool { return firstTitleHasFocus(screen) })
	before := screen.Snapshot(display.Bounds())
	actions <- input.Action{Kind: input.OK, At: pressed}
	actions <- input.Action{Kind: input.HomeHeld} // taken once the OK is handled
	if !bytes.Equal(screen.Snapshot(display.Bounds()).Pix, before.Pix) {
		t.Fatal("the old OK resumed the title")
	}
	stop()
}

func TestHomeDoesNotWaitForAnOlderAnswer(t *testing.T) {
	var asked atomic.Int32
	films := answering(t, func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) == 1 {
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, `{"Items":[{"Id":"a","Type":"Movie","Name":"A film","RunTimeTicks":12000000000,"UserData":{"PlaybackPositionTicks":3000000000}}]}`)
	})
	screen, actions, stop := homeRun(t, films)
	waitFor(t, "the first request", func() bool { return asked.Load() == 1 })
	actions <- input.Action{Kind: input.Home, At: time.Now()}
	waitFor(t, "the answer to Home", func() bool { return firstTitleHasFocus(screen) })
	stop()
}
