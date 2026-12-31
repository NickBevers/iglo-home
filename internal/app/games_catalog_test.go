package app

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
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

type recentFixture struct {
	gameFixture
	recent []games.Game
	err    error
}

func (f *recentFixture) Recent(context.Context) ([]games.Game, error) {
	return f.recent, f.err
}

func (f *recentFixture) RemoveRecent(context.Context, string, games.Save) error { return f.err }

// focused says that a header button has the focus colours.
func (d *catalogPaintDisplay) focused(box image.Rectangle) bool { return d.edge(box) == theme.Focus }

// edge is the colour of the left border of a box.
func (d *catalogPaintDisplay) edge(box image.Rectangle) color.RGBA {
	x, y := box.Min.X+1, (box.Min.Y+box.Max.Y)/2
	return d.Snapshot(image.Rect(x, y, x+1, y+1)).RGBAAt(x, y)
}

func searchBox() image.Rectangle {
	return image.Rect(theme.SectionSearchLeft, theme.SectionHeaderCenterY, theme.SectionSearchRight, theme.SectionHeaderCenterY+1)
}

func TestConsoleCardNavigation(t *testing.T) {
	queries := make(chan string, 10)
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 20)}
	actions := make(chan input.Action, 10)
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	go func() {
		g := gamesScreen{catalog: &recentFixture{gameFixture: gameFixture{queries: queries}}}
		_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions}).run(ctx, "Games", g.consoles)
		done <- err
	}()
	press := func(key input.Kind) { actions <- input.Action{Kind: key} }
	searchFocused := func() bool { return screen.focused(searchBox()) }
	card := func(position int) image.Rectangle {
		left := theme.Left + position*(theme.EventCardWidth+theme.EventCardGap)
		return image.Rect(left, theme.EventCardTop, left+theme.EventCardWidth, theme.EventCardTop+theme.EventCardHeight)
	}
	cardFocused := func(position int, accent color.NRGBA) func() bool {
		return func() bool { return screen.edge(card(position)) == color.RGBA(accent) }
	}
	first := cardFocused(0, theme.GameWaterfall.Inks[theme.GameAccent])
	screen.waitForPage(t)
	waitFor(t, "first console, because nothing was played", first)
	press(input.Right)
	waitFor(t, "second console", cardFocused(1, theme.GameIgloo.Inks[theme.GameAccent]))
	press(input.Left)
	waitFor(t, "first console", first)
	press(input.Up)
	waitFor(t, "search", searchFocused)
	press(input.Down)
	waitFor(t, "first console after search", first)
	press(input.OK)
	screen.waitForPage(t)
	assertReceived(t, queries, "gba//")
	press(input.Back)
	screen.waitForPage(t)
	waitFor(t, "return to the console", first)
	press(input.Back)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRecentlyPlayed(t *testing.T) {
	f := &recentFixture{gameFixture: gameFixture{launches: make(chan string, 3)}}
	client, err := games.New(games.Options{
		DirectHost: "games:48989", Executable: "true",
		StreamHandoff: func(title string, _ image.Image, _ func() error) error {
			f.launches <- title
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	open := (gamesScreen{client: client, catalog: f}).consoles
	picker, err := open(t.Context())
	if err != nil || len(picker.gameHome.Rows[gamehome.Recent]) != 0 || picker.entries[0].row.Title != "Search" || picker.initialFocus != 1 {
		t.Fatalf("picker: %v, %v", picker, err)
	}
	if first := picker.gameHome.Rows[gamehome.Consoles][0]; first.System != "gba" || first.Note != "Games that you play will show here first." {
		t.Fatalf("first card: %+v", first)
	}
	f.err = games.ErrRecentUnavailable
	older, err := open(t.Context())
	if err != nil || len(older.gameHome.Rows[gamehome.Recent]) != 0 || older.gameHome.Rows[gamehome.Consoles][0].Note != "" {
		t.Fatalf("older service: %v, %v", older, err)
	}
	f.err = games.ErrHostOffline
	broken, err := open(t.Context())
	if err != nil || !broken.gameHome.Partial || broken.gameHome.Rows[gamehome.Consoles][0].Note != f.err.Error() {
		t.Fatalf("no recent games: %v, %v", broken, err)
	}
	f.err = nil
	f.recent = []games.Game{
		{ID: "second", SystemID: "gba", Title: "Second", HasCover: true},
		{ID: "removed", SystemID: "gone", Title: "Missing"},
		{ID: "second", SystemID: "gba", Title: "Duplicate"},
		{ID: "first", SystemID: "gba", Title: "First"},
	}
	page, err := open(t.Context())
	if err != nil || len(page.entries) != 5 || len(page.gameHome.Rows[gamehome.Recent]) != 2 || page.entries[2].row.Title != "First" {
		t.Fatalf("recent games: %v, %v", page, err)
	}
	entry := page.entries[page.initialFocus]
	if entry.row.Detail != "Game Boy Advance" || entry.artID != "game:second" || entry.art == nil || !entry.keepPage {
		t.Fatalf("recent tile: %+v", entry.row)
	}
	// A recent game shows its choices first, also with nothing to continue from.
	var next openPage
	if err := entry.play(t.Context(), nil, nil); !errors.As(err, &next) {
		t.Fatal("no choice", err)
	}
	choice, err := next.loader(t.Context())
	if err != nil || len(choice.entries) != 2 {
		t.Fatalf("choice page: %+v, %v", choice, err)
	}
	if err := choice.entries[0].run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"second", "Second", "prepared"} {
		assertReceived(t, f.launches, want)
	}
}

func TestHomeReleasesTheDirectLaunchAfterMoonlightExits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	f := gameFixture{launches: make(chan string, 4)}
	client, err := games.New(games.Options{
		DirectHost: "games:48989", Executable: path,
		StreamHandoff: func(_ string, _ image.Image, run func() error) error {
			f.launches <- "starting"
			err := run()
			f.launches <- "restored"
			return err
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	actions := make(chan input.Action)
	done := make(chan error, 1)
	go func() {
		done <- (gamesScreen{client: client, catalog: f}).launch(ctx, actions, games.Game{ID: "second"}, nil, games.LaunchOptions{})
	}()
	assertReceived(t, f.launches, "second")
	assertReceived(t, f.launches, "starting")
	actions <- input.Action{Kind: input.Home, Source: input.ControllerMode}
	select {
	case actions <- input.Action{Kind: input.Home, Source: input.CEC}:
	case err := <-done:
		t.Fatalf("the controller mode button ended the stream: %v", err)
	case <-ctx.Done():
		t.Fatal("the game stopped processing inputs")
	}
	if err := <-done; !errors.Is(err, errReturnHome) {
		t.Fatalf("Home: %v", err)
	}
	assertReceived(t, f.launches, "restored")
	assertReceived(t, f.launches, "prepared")
}

func TestGamesReturnToTileAndSearch(t *testing.T) {
	f := gameFixture{queries: make(chan string, 10), launches: make(chan string, 20)}
	client, err := games.New(games.Options{
		Host: "wolf", Executable: "true",
		StreamHandoff: func(title string, _ image.Image, _ func() error) error {
			f.launches <- title
			return nil
		},
	})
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
			frame() // the page of the game
			frame() // with all that it found
			press(input.OK)
			assertReceived(t, f.launches, "second")
			assertReceived(t, f.launches, "Second")
			assertReceived(t, f.launches, "prepared")
			frame() // back on the page of the game
			frame() // which loads again
			press(input.Back)
			frame()
		}
	}
	screen.waitForPage(t)
	searchX, searchY := theme.SectionSearchLeft+1, theme.SectionHeaderCenterY
	searchFocused := func() bool {
		return screen.Snapshot(image.Rect(searchX, searchY, searchX+1, searchY+1)).RGBAAt(searchX, searchY) == theme.Focus
	}
	press(input.Up)
	waitFor(t, "picker search", searchFocused)
	press(input.Left) // nothing there
	press(input.Down)
	waitFor(t, "a console", func() bool { return !searchFocused() })
	press(input.OK)
	screen.waitForPage(t)
	assertReceived(t, f.queries, "gba//")
	assertReceived(t, f.queries, "gba//next") // the list is short
	time.Sleep(100 * time.Millisecond)
	for len(screen.fullFrames) > 0 {
		<-screen.fullFrames
	}
	press(input.Right)
	playTwice()
	press(input.Up)
	waitFor(t, "grid search", searchFocused)
	press(input.Right)
	waitFor(t, "header control", func() bool { return !searchFocused() })
	press(input.Left)
	waitFor(t, "return to search", searchFocused)
	press(input.OK)
	frame() // the search needs no load
	actions <- input.Action{Kind: input.Text, Text: "game"}
	assertReceived(t, f.queries, "gba/game/")
	press(input.Right)
	screen.waitForPage(t) // the match has the focus
	press(input.Right)
	playTwice()
	for range 4 { // the match, the keyboard, the list and the start page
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
	if cards := page.gameHome.Rows[gamehome.Consoles]; len(cards) != 2 || cards[0].Detail != "2 games" || cards[1].Detail != "0 games" {
		t.Fatalf("cards: %+v", cards)
	}
	empty, err := page.entries[page.initialFocus+1].open(t.Context())
	if err != nil || empty.gameHome.Rows[gamehome.Choices][0].Title != "No games yet" || empty.entries[0].row.Title != "Search" {
		t.Fatalf("empty console: %v, %v", empty, err)
	}
	search, err := page.entries[0].open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	matches, err := search.search("game")(t.Context())
	if err != nil || matches.entries[1].row.Detail != "Game Boy Advance" {
		t.Fatalf("missing console: %v, %v", matches, err)
	}
	assertReceived(t, f.queries, "/game/")
	direct, err := games.New(games.Options{DirectHost: "games:48989"})
	if err != nil {
		t.Fatal(err)
	}
	page, err = (gamesScreen{catalog: f, client: direct}).consoles(t.Context())
	if err != nil || len(page.entries) != 3 || page.entries[0].row.Title != "Search" || page.gameHome.Rows[gamehome.Consoles][0].System != "gba" {
		t.Fatalf("direct games picker: %v, %v", page, err)
	}
	f.offline = true
	wolf, err := games.New(games.Options{Host: "wolf"})
	if err != nil {
		t.Fatal(err)
	}
	page, err = (gamesScreen{catalog: f, client: wolf}).consoles(t.Context())
	if err != nil || page.entries[2].row.Title != "Wolf apps" || page.entries[2].open == nil || !page.entries[page.initialFocus].reload {
		t.Fatalf("missing Wolf fallback: %v, %v", page, err)
	}
}

func TestGameSearchRejectedToken(t *testing.T) {
	route := catalogRoute{page: catalogPage{gameScope: "All consoles"}, search: &catalogSearch{}, query: "game"}
	route.clearGames()
	route.foundGames(catalogPage{}, games.ErrTVToken)
	if typing := route.typing(); typing == nil || typing.Hint != games.ErrTVToken.Error() {
		t.Fatalf("missing token guidance or keyboard focus: %+v", typing)
	}
}
