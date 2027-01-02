package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// historyFixture keeps a recent list that entries can leave.
type historyFixture struct {
	extrasFixture
	list      *[]games.Game
	removeErr error
}

func (f historyFixture) Recent(context.Context) ([]games.Game, error) {
	f.calls <- "recent"
	return slices.Clone(*f.list), nil
}

func (f historyFixture) RemoveRecent(_ context.Context, id string, save games.Save) error {
	f.calls <- "remove " + id + " " + string(save)
	if f.removeErr == nil {
		*f.list = slices.DeleteFunc(*f.list, func(g games.Game) bool { return g.ID == id && g.Save == save })
	}
	return f.removeErr
}

func testHistory(list ...games.Game) historyFixture {
	return historyFixture{extrasFixture: testExtras(), list: &list}
}

var (
	mainEntry  = games.Game{ID: "g", SystemID: "gba", Title: "Emerald"}
	eventEntry = games.Game{ID: "g", SystemID: "gba", Title: "Emerald", Save: games.EventSave}
)

// choicePage follows the command of an entry to the page that it loads.
func choicePage(t *testing.T, err error) catalogPage {
	t.Helper()
	var next openPage
	if !errors.As(err, &next) {
		t.Fatal("no page", err)
	}
	page, err := next.loader(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestGameAutosaveSetting(t *testing.T) {
	for name, test := range map[string]struct {
		system string
		on     bool
		want   []string
	}{
		"on":  {"snes", true, []string{"launch g auto ", "launch g auto c"}},
		"off": {"gba", false, []string{"launch g plain ", "launch g auto c"}},
		"gc":  {"gc", true, []string{"launch g plain "}},
	} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			f.checkpoints = []games.Checkpoint{{ID: "c", Kind: "auto", Created: testNow, Compatible: true}}
			g := testGames(t, f)
			g.autosave.enabled = test.on
			page := lookUp(t, g, games.Game{ID: "g", SystemID: test.system})
			starts := []*gameStart{page.entries[0].start}
			resume := g.visiting(mainEntry, nil).pointsPage(games.Game{ID: "g", SystemID: test.system}, games.MainSave, f.checkpoints)
			want := test.want
			if test.system != "gc" {
				starts = []*gameStart{page.entries[0].start, resume.entries[0].start}
				want = append([]string{"checkpoints"}, want...)
			}
			for _, start := range starts {
				if err := playNow(t.Context(), nil, start); err != nil {
					t.Fatal(err)
				}
			}
			if calls := f.sent(); !slices.Equal(calls, want) {
				t.Errorf("calls %q, want %q", calls, want)
			}
		})
	}
}

func TestRecentEventEntry(t *testing.T) {
	f := testHistory(eventEntry, mainEntry)
	var streams int
	client, err := games.New(games.Options{Host: "wolf", Executable: "true", StreamHandoff: func(display.Picture, func() error) error {
		streams++
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	g := gamesScreen{client: client, catalog: f}
	list, err := g.consoles(t.Context())
	if err != nil || len(list.gameHome.Rows[gamehome.Recent]) != 2 {
		t.Fatal(list.entries, err)
	}
	if tiles := list.gameHome.Rows[gamehome.Recent]; tiles[0].Save != "Event save" || tiles[1].Save != "Main save" {
		t.Fatalf("tiles: %+v", tiles)
	}
	if list.entries[1].row.Detail != "Event save" || list.entries[1].row.Title != "Emerald" || list.entries[2].row.Detail != "Game Boy Advance" {
		t.Fatalf("cards: %+v, %+v", list.entries[1].row, list.entries[2].row)
	}
	cover := image.NewRGBA(image.Rect(0, 0, 1, 1))
	for _, entry := range list.entries[1:3] {
		page := choicePage(t, entry.play(t.Context(), nil, cover))
		if last := page.entries[len(page.entries)-1]; last.row.Title != "Remove" || last.row.Detail != "From Recently played" {
			t.Fatal("last row", last.row.Title)
		}
		if visit := page.game.visit; visit.Title != "Emerald" || visit.cover != image.Image(cover) {
			t.Error("the page lost the title or the artwork")
		}
		if err := playNow(t.Context(), nil, page.entries[0].start); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"recent", "checkpoints event", "launch g plain  event", "checkpoints", "launch g plain "}
	if calls := f.sent(); !slices.Equal(calls, want) {
		t.Errorf("calls %q, want %q", calls, want)
	}
	if streams != 2 {
		t.Error(streams, "streams")
	}
	// The console list and search give the same game without the row.
	f.eventSave = true
	for _, entry := range lookUp(t, testGames(t, f.extrasFixture), mainEntry).entries {
		if entry.key == "remove" {
			t.Error("remove card outside Recently played")
		}
	}
}

func TestRemovePage(t *testing.T) {
	failure := games.ErrRemoveUnsupported
	for save, body := range map[games.Save]string{
		games.MainSave:  "Your saves and checkpoints stay.",
		games.EventSave: "Your event save and checkpoints stay.",
	} {
		g := testGames(t, testExtras())
		choice := g.startPage(mainEntry, save, nil, gameExtras{}, func(context.Context) error { return failure })
		confirm := choicePage(t, choice.entries[len(choice.entries)-1].run(t.Context(), nil))
		ask := confirm.game.Dialog
		if ask.Meta != "Emerald" || ask.Heading != "Remove from Recently played?" || ask.Text != body || ask.Error != "" || !confirm.confirms || confirm.initialFocus != 0 ||
			confirm.entries[0].row.Title != "Cancel" || !confirm.entries[0].fresh || !confirm.entries[1].fresh || !slices.Equal(ask.Buttons, []string{"Cancel", "Remove"}) {
			t.Fatalf("confirmation: %+v", confirm)
		}
		failed := choicePage(t, confirm.entries[1].run(t.Context(), nil))
		if failed.closes != 0 || failed.game.Dialog.Error != failure.Error() || failed.game.Dialog.Text != body || failed.entries[0].row.Title != "Cancel" {
			t.Fatalf("failure: %+v", failed)
		}
	}
}

func TestRemoveFromRecentlyPlayed(t *testing.T) {
	for name, failure := range map[string]error{"removed": nil, "failed": games.ErrHostOffline} {
		t.Run(name, func(t *testing.T) {
			f := testHistory(mainEntry, eventEntry)
			f.removeErr = failure
			g := testGames(t, f.extrasFixture)
			g.catalog = f
			screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)}
			r := extrasRun{t: t, screen: screen, actions: make(chan input.Action, 20), done: make(chan error, 1), calls: f.calls}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			go func() {
				_, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions}).run(ctx, "Games", g.consoles)
				r.done <- err
			}()
			press := func(key input.Kind) { r.actions <- input.Action{Kind: key} }
			screen.waitForPage(t)
			r.expect("recent")
			r.page(input.OK) // the main entry
			r.expect("checkpoints")
			press(input.Right)
			press(input.OK) // the question is there at once
			r.frame()
			press(input.OK) // too early, or Cancel would load the choices
			r.quiet()
			confirmable()
			r.page(input.OK) // Cancel
			r.expect("checkpoints")
			press(input.OK) // the card kept the focus
			r.frame()
			press(input.Right)
			press(input.OK) // too early, or Remove would be sent
			r.quiet()
			confirmable()
			r.page(input.OK)
			r.expect("remove g ")
			if failure != nil {
				confirmable()
				r.page(input.OK) // still the confirmation, on Cancel
				r.expect("checkpoints")
				r.back(1)
				r.expect("recent") // the list loads again on return
				r.frame()
				r.finish()
				return
			}
			r.expect("recent")
			r.frame()        // the new list, after the removal page and the old list
			r.page(input.OK) // the next entry took its place
			r.expect("checkpoints event")
			press(input.Right)
			press(input.OK)
			r.frame()
			press(input.Right)
			confirmable()
			r.page(input.OK)
			r.expect("remove g event", "recent")
			card := image.Rect(theme.Left, theme.EventCardTop, theme.Right, theme.EventCardTop+theme.EventCardHeight)
			waitFor(t, "the consoles, without a recent game", func() bool {
				return screen.edge(card) == color.RGBA(theme.GameWaterfall.Inks[theme.GameAccent])
			})
			r.finish()
		})
	}
}

// flakyEvents fails the event lookup on demand.
type flakyEvents struct {
	extrasFixture
	down *atomic.Bool
	gone bool // the answer then succeeds, without an event save
}

func (f flakyEvents) Events(ctx context.Context, id string) (games.EventList, error) {
	if f.down.Load() {
		if f.gone {
			return games.EventList{}, nil
		}
		return games.EventList{}, games.ErrHostOffline
	}
	return f.extrasFixture.Events(ctx, id)
}

func TestFailedEventLaunchNeverStartsMainSave(t *testing.T) {
	for name, gone := range map[string]bool{"lookup fails": false, "save is gone": true} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			f.eventSave, f.busy = true, new(atomic.Bool)
			f.busy.Store(true)
			g := testGames(t, f)
			down := new(atomic.Bool)
			g.catalog = flakyEvents{f, down, gone}
			r := startGames(t, g, f, make(chan input.Action, 20))
			r.page(input.OK)
			r.expect("checkpoints")
			r.actions <- input.Action{Kind: input.Right} // Event save
			down.Store(true)
			r.page(input.OK) // the page of the event save
			r.expect("checkpoints event")
			key := func(kind input.Kind, calls ...string) {
				r.quiet()
				r.actions <- input.Action{Kind: kind}
				r.expect(calls...)
			}
			for range 2 {
				key(input.OK, "launch g auto  event") // fails, and Try again gets the focus
			}
			key(input.Back, "checkpoints event")
			key(input.OK, "launch g auto  event")
			key(input.Back, "checkpoints event")
			key(input.Back, "checkpoints")
			key(input.OK, "checkpoints event") // Event save kept the focus
			key(input.OK, "launch g auto  event")
			key(input.Back, "checkpoints event")
			key(input.Back, "checkpoints")
			key(input.Back)
			r.quiet()
			r.finish()
		})
	}
}

func (f flakyEvents) Checkpoints(ctx context.Context, id string, save games.Save) ([]games.Checkpoint, error) {
	list, err := f.extrasFixture.Checkpoints(ctx, id, save)
	if f.down.Load() {
		return nil, games.ErrHostOffline
	}
	return list, err
}

func TestFailedEventCardLaunchStaysOnEventSave(t *testing.T) {
	f := testExtras()
	f.eventPoints = []games.Checkpoint{{ID: "c", Kind: "auto", Created: testNow, Compatible: true}}
	g := testGames(t, f)
	down := new(atomic.Bool)
	g.catalog = flakyEvents{f, down, false}
	r := startList(t, f.calls, func(context.Context) (catalogPage, error) {
		return catalogPage{title: "Recently played", entries: []catalogEntry{command("Emerald", func(context.Context, <-chan input.Action) error {
			return g.choose(eventEntry, games.EventSave, nil, func(context.Context) error { return nil })
		})}}, nil
	})
	r.page(input.OK)
	r.expect("checkpoints event")
	r.move(input.Right)
	r.page(input.OK) // the checkpoints
	r.expect("checkpoints event")
	down.Store(true)
	key := func(kind input.Kind, calls ...string) {
		r.quiet()
		r.actions <- input.Action{Kind: kind}
		r.expect(calls...)
	}
	key(input.OK, "launch g auto c event", "checkpoints event") // the list loads again after the game
	// The old checkpoint may no longer be the latest, so it goes.
	key(input.OK, "checkpoints event") // only Retry
	key(input.Back, "checkpoints event")
	// The event save stays the one that starts.
	key(input.OK, "launch g auto  event", "checkpoints event")
}

// namedFixture says of which game and save the checkpoints are asked.
type namedFixture struct{ historyFixture }

func (f namedFixture) Checkpoints(_ context.Context, id string, save games.Save) ([]games.Checkpoint, error) {
	f.calls <- fmt.Sprintf("checkpoints %s %q", id, save)
	return nil, nil
}

func TestRecentReloadsOnReturn(t *testing.T) {
	// A launch from Search moves a game to the front, and a gift adds one.
	const ruby = `checkpoints h ""`
	f := testHistory(mainEntry, games.Game{ID: "h", SystemID: "gba", Title: "Ruby"})
	g := testGames(t, f.extrasFixture)
	g.catalog = namedFixture{f}
	var failed atomic.Bool
	r := startList(t, f.calls, func(ctx context.Context) (catalogPage, error) {
		if failed.CompareAndSwap(true, false) {
			g := g
			g.catalog = gameFixture{offline: true}
			return g.consoles(ctx)
		}
		return g.consoles(ctx)
	})
	r.expect("recent")
	r.actions <- input.Action{Kind: input.Right} // Ruby
	r.page(input.OK)
	r.expect(ruby)
	*f.list = []games.Game{eventEntry, (*f.list)[0], (*f.list)[1]}
	r.back(1)
	r.expect("recent")
	r.frame()
	r.page(input.OK) // the focus followed Ruby to the third card
	r.expect(ruby)
	// A failed reload, then Refresh, returns to the same card.
	failed.Store(true)
	r.back(1)
	r.frame()
	r.page(input.OK) // Refresh
	r.expect("recent")
	r.page(input.OK)
	r.expect(ruby) // Ruby, and not the event save in front
}

// startList runs the catalogue on one list.
func startList(t *testing.T, calls chan string, root catalogLoader) extrasRun {
	t.Helper()
	r := extrasRun{t: t, screen: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)},
		actions: make(chan input.Action, 20), done: make(chan error, 1), calls: calls}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	go func() {
		_, err := (catalogContext{display: r.screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions}).run(ctx, "Games", root)
		r.done <- err
	}()
	r.screen.waitForPage(t)
	return r
}

func TestHistoryWaitsForARunningChange(t *testing.T) {
	for name, start := range map[string]func(func()) error{
		"removal": func(wait func()) error {
			page := gamesScreen{}.visiting(mainEntry, nil).page(games.MainSave)
			return page.removal(0, "", func(context.Context) error { wait(); return nil }).entries[1].run(t.Context(), nil)
		},
		"gift": func(wait func()) error {
			page := gamesScreen{}.visiting(mainEntry, nil).page(games.MainSave)
			return page.restore(0, "", "", func(context.Context) error { wait(); return nil }).entries[1].run(t.Context(), nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			release := make(chan struct{})
			// The page never loads, as after Home. The change still ends.
			if err := start(func() { <-release }); !errors.As(err, new(openPage)) {
				t.Fatal(err)
			}
			f := testHistory(mainEntry)
			load := gamesScreen{catalog: f}.consoles
			gone, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := load(gone); !errors.Is(err, context.Canceled) {
				t.Fatal("an abandoned load kept waiting:", err)
			}
			loaded := make(chan struct{})
			go func() {
				defer close(loaded)
				_, _ = load(context.Background())
			}()
			f.quietCalls(t)
			close(release)
			assertReceived(t, f.calls, "recent")
			<-loaded
		})
	}
}

func (f historyFixture) quietCalls(t *testing.T) {
	t.Helper()
	select {
	case call := <-f.calls:
		t.Fatal("asked too early:", call)
	case <-time.After(100 * time.Millisecond):
	}
}

// coverFixture has one game with a red cover.
type coverFixture struct{ gameFixture }

func (coverFixture) Games(context.Context, string, string, string) (games.Page, error) {
	return games.Page{Games: []games.Game{{ID: "first", SystemID: "gba", Title: "First", HasCover: true}}}, nil
}

func (coverFixture) Cover(context.Context, string) (io.ReadCloser, error) {
	cover := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(cover, cover.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	var data bytes.Buffer
	err := png.Encode(&data, cover)
	return io.NopCloser(&data), err
}

// shows looks for one colour in a frame.
func shows(frame *image.RGBA, ink color.RGBA) bool {
	if frame == nil {
		return false
	}
	for i := 0; i < len(frame.Pix); i += 4 {
		if frame.Pix[i] == ink.R && frame.Pix[i+1] == ink.G && frame.Pix[i+2] == ink.B {
			return true
		}
	}
	return false
}

func TestCardCoverReachesTheStream(t *testing.T) {
	covers := make(chan bool, 1)
	client, err := games.New(games.Options{Host: "wolf", Executable: "true", StreamHandoff: func(picture display.Picture, _ func() error) error {
		covers <- shows(picture.Frame, color.RGBA{R: 255, A: 255})
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	f := coverFixture{gameFixture{launches: make(chan string, 8)}}
	library := gameLibrary{gamesScreen: gamesScreen{client: client, catalog: f}, labels: map[string]string{"gba": "Game Boy Advance"}}
	r := startList(t, make(chan string), library.list("gba", "", ""))
	waitFor(t, "the card's cover", func() bool {
		frame := r.screen.Snapshot(display.Bounds())
		for i := 0; i < len(frame.Pix); i += 4 {
			if frame.Pix[i] == 255 && frame.Pix[i+1] == 0 && frame.Pix[i+2] == 0 {
				return true
			}
		}
		return false
	})
	r.actions <- input.Action{Kind: input.OK}
	r.frame()
	r.actions <- input.Action{Kind: input.OK} // Start
	select {
	case cover := <-covers:
		if !cover {
			t.Fatal("the last picture has no artwork")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no stream")
	}
}

func TestLongEventDescriptionWraps(t *testing.T) {
	long := "Take the ferry from Lilycove City to Navel Rock to battle Ho-Oh and Lugia."
	f := testExtras()
	f.events = []games.Event{{ID: "e", Title: "Ticket", Detail: long}}
	page, err := testGames(t, f).events(mainEntry, nil)(t.Context())
	if err != nil || page.scene.Events[0].Detail != long || page.entries[0].row.Detail != "" {
		t.Fatal(page.entries, err)
	}
}

func TestAutosaveTextFitsItsRow(t *testing.T) {
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	pages := settings.Pages{}
	addGameAutosave(&pages, &gameAutosave{})
	detail := pages.Sections[settings.Games][0].Rows[0].Detail
	// The row keeps this much for its On or Off value and switch.
	const value = 240
	if width, room := fonts.Width(theme.MinText, detail), theme.Right-theme.FilmRailContentLeft-value; width > room {
		t.Errorf("%q is %d pixels wide, room %d", detail, width, room)
	}
}

// newerPoints lists a newer checkpoint from the third answer on.
type newerPoints struct {
	extrasFixture
	asked *atomic.Int32
}

func (f newerPoints) Checkpoints(ctx context.Context, id string, save games.Save) ([]games.Checkpoint, error) {
	point := games.Checkpoint{ID: "old", Kind: "auto", Created: testNow, Compatible: true}
	if f.asked.Add(1) > 2 {
		point.ID = "new"
	}
	_, err := f.extrasFixture.Checkpoints(ctx, id, save)
	return []games.Checkpoint{point}, err
}

func TestFailedGameLoadsTheLatestCheckpoint(t *testing.T) {
	f := testExtras()
	f.busy = new(atomic.Bool)
	f.busy.Store(true)
	g := testGames(t, f)
	g.catalog = newerPoints{f, new(atomic.Int32)}
	r := startGames(t, g, f, make(chan input.Action, 20))
	r.page(input.OK)
	r.expect("checkpoints")
	r.move(input.Right)
	r.page(input.OK) // the checkpoints
	r.expect("checkpoints")
	r.actions <- input.Action{Kind: input.OK} // Latest checkpoint
	r.expect("launch g auto old")
	r.quiet()
	r.actions <- input.Action{Kind: input.Back} // from the error
	r.expect("checkpoints")
	r.quiet()
	r.actions <- input.Action{Kind: input.OK}
	r.expect("launch g auto new")
}
