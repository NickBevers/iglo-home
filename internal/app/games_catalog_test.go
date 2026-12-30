package app

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

type gameFixture struct {
	games.Catalog
	queries, launches chan string
	offline           bool
}

func (f gameFixture) Systems(context.Context) ([]games.System, error) {
	if f.offline {
		return nil, context.DeadlineExceeded
	}
	return []games.System{{ID: "gba", Label: "Game Boy Advance", Count: 2}, {ID: "empty", Label: "Empty"}}, nil
}

func (f gameFixture) Games(_ context.Context, system, query, cursor string) (games.Page, error) {
	if system == "empty" {
		return games.Page{}, nil
	}
	f.queries <- system + "/" + query + "/" + cursor
	matches := []games.Game{{ID: "first", SystemID: "gba", Title: "First"}, {ID: "second", SystemID: "gba", Title: "Second"}}
	if query != "" {
		return games.Page{Games: matches}, nil
	}
	if cursor == "" {
		return games.Page{Games: matches[:1], NextCursor: "next"}, nil
	}
	return games.Page{Games: matches[1:]}, nil
}

// The plain fixture is a catalog with nothing to choose from.
func (gameFixture) Checkpoints(context.Context, string, games.Save) ([]games.Checkpoint, error) {
	return nil, nil
}

func (gameFixture) Events(context.Context, string) (games.EventList, error) {
	return games.EventList{}, games.ErrNoRoute
}

func (gameFixture) SaveBackups(context.Context, string) ([]games.SaveBackup, error) {
	return nil, games.ErrNoRoute
}

func (f gameFixture) Prepare(_ context.Context, id, request string, _ games.LaunchOptions) (games.Launch, error) {
	if request == "" {
		return games.Launch{}, context.Canceled
	}
	f.launches <- id
	return games.Launch{ID: "prepared", App: "Game session"}, nil
}

func (f gameFixture) Cancel(ctx context.Context, id string) error {
	if ctx.Err() == nil {
		f.launches <- id
	}
	return ctx.Err()
}

func TestGamesReturnToTileAndSearch(t *testing.T) {
	f := gameFixture{queries: make(chan string, 10), launches: make(chan string, 20)}
	client, err := games.New(games.Options{Host: "wolf", Executable: "true", Handoff: func(func() error) error { f.launches <- "stream"; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	g := gamesScreen{client: client, catalog: f}
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 20)}
	actions := make(chan input.Action, 20)
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	go func() {
		_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions}).run(ctx, "Games", g.consoles)
		done <- err
	}()
	press := func(key input.Kind) { actions <- input.Action{Kind: key} }
	frame := func() {
		t.Helper()
		select {
		case <-screen.fullFrames:
		case <-time.After(3 * time.Second):
			t.Fatal("missing frame")
		}
	}
	playTwice := func() {
		t.Helper()
		for range 2 {
			press(input.OK)
			assertReceived(t, f.launches, "second")
			assertReceived(t, f.launches, "stream")
			assertReceived(t, f.launches, "prepared")
			frame() // looking up
			frame() // back on the page
		}
	}
	screen.waitForPage(t)
	searchX, searchY := theme.SectionSearchLeft+1, theme.SectionHeaderCenterY
	searchFocused := func() bool {
		return screen.Snapshot(image.Rect(searchX, searchY, searchX+1, searchY+1)).RGBAAt(searchX, searchY) == theme.Focus
	}
	press(input.Up)
	waitFor(t, "picker search", searchFocused)
	press(input.Left)
	waitFor(t, "Wolf apps", func() bool { return !searchFocused() })
	press(input.Right)
	press(input.Down)
	press(input.OK)
	screen.waitForPage(t)
	assertReceived(t, f.queries, "gba//")
	press(input.Right)
	press(input.OK)
	screen.waitForPage(t)
	assertReceived(t, f.queries, "gba//next")
	playTwice()
	press(input.Up)
	waitFor(t, "grid search", searchFocused)
	press(input.Right)
	waitFor(t, "header control", func() bool { return !searchFocused() })
	press(input.Left)
	waitFor(t, "return to search", searchFocused)
	press(input.OK)
	screen.waitForPage(t)
	actions <- input.Action{Kind: input.Text, Text: "game"}
	assertReceived(t, f.queries, "gba/game/")
	press(input.Right)
	x, y := theme.SearchResultsLeft+theme.RowRadius+2, theme.SearchResultsTop+theme.SearchGroupHeight+1
	waitFor(t, "focus on game", func() bool { return screen.Snapshot(image.Rect(x, y, x+1, y+1)).RGBAAt(x, y) == theme.Focus })
	press(input.Right)
	playTwice()
	for range 3 {
		press(input.Back)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestGamesPicker(t *testing.T) {
	f := gameFixture{queries: make(chan string, 1)}
	page, err := (gamesScreen{catalog: f}).consoles(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	empty, err := page.entries[page.initialFocus+1].open(t.Context())
	if err != nil || empty.gallery.Empty == nil || empty.entries[0].row.Title != "Search" {
		t.Fatalf("empty console: %v, %v", empty, err)
	}
	search, err := page.entries[page.gallery.SearchIndex()].open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	matches, err := search.search("game")(t.Context())
	if err != nil || matches.entries[0].row.Detail != "Game Boy Advance" {
		t.Fatalf("missing console: %v, %v", matches, err)
	}
	assertReceived(t, f.queries, "/game/")
	f.offline = true
	page, err = (gamesScreen{catalog: f, client: &games.Client{}}).consoles(t.Context())
	if err != nil || page.entries[0].row.Title != "Wolf apps" || page.entries[0].open == nil || !page.entries[page.initialFocus].reload {
		t.Fatalf("missing Wolf fallback: %v, %v", page, err)
	}
}

func TestGameSearchRejectedToken(t *testing.T) {
	route := catalogRoute{page: catalogPage{gameScope: "All consoles"}, search: &catalogSearch{}, query: "game"}
	route.clearSearch()
	route.updateSearch(catalogPage{}, games.ErrTVToken)
	if view := route.searchView("Games", nil); view.Notice != games.ErrTVToken.Error() || view.Key < 0 {
		t.Fatalf("missing token guidance or keyboard focus: %+v", view)
	}
}
