package app

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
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
			starts := []catalogAction{page.start}
			want := test.want
			if test.system != "gc" {
				starts = []catalogAction{page.entries[0].run, page.entries[1].run}
				want = append([]string{"checkpoints"}, want...)
			}
			for _, start := range starts {
				if err := start(t.Context(), nil); err != nil {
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
	var titles []string
	var covers []image.Image
	client, err := games.New(games.Options{Host: "wolf", Executable: "true", StreamHandoff: func(title string, cover image.Image, _ func() error) error {
		titles, covers = append(titles, title), append(covers, cover)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	g := gamesScreen{client: client, catalog: f}
	library := gameLibrary{g, map[string]string{"gba": "Game Boy Advance"}}
	list, err := library.recent(f)(t.Context())
	if err != nil || len(list.entries) != 3 {
		t.Fatal(list.entries, err)
	}
	if list.entries[1].row.Detail != "Event save" || list.entries[1].row.Title != "Emerald" || list.entries[2].row.Detail != "Game Boy Advance" {
		t.Fatalf("cards: %+v, %+v", list.entries[1].row, list.entries[2].row)
	}
	cover := image.NewRGBA(image.Rect(0, 0, 1, 1))
	for _, entry := range list.entries[1:] {
		page := choicePage(t, entry.play(t.Context(), nil, cover))
		if last := page.entries[len(page.entries)-1]; last.row.Title != "Remove from Recently played" {
			t.Fatal("last row", last.row.Title)
		}
		if err := page.entries[0].run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"recent", "checkpoints event", "launch g plain  event", "checkpoints", "launch g plain "}
	if calls := f.sent(); !slices.Equal(calls, want) {
		t.Errorf("calls %q, want %q", calls, want)
	}
	if !slices.Equal(titles, []string{"Emerald", "Emerald"}) || covers[0] != image.Image(cover) || covers[1] != image.Image(cover) {
		t.Error("the stream start lost the title or the artwork", titles)
	}
	// The console list and search give the same game without the row.
	f.eventSave = true
	for _, entry := range lookUp(t, testGames(t, f.extrasFixture), mainEntry).entries {
		if entry.key == "remove" {
			t.Error("remove row outside Recently played")
		}
	}
}

func TestRemovePage(t *testing.T) {
	failure := games.ErrRemoveUnsupported
	for save, body := range map[games.Save]string{
		games.MainSave:  "Remove from Recently played? Your saves and checkpoints stay.",
		games.EventSave: "Remove from Recently played? Your event save and checkpoints stay.",
	} {
		g := testGames(t, testExtras())
		choice := g.startPage(mainEntry, save, nil, gameExtras{}, func(context.Context) error { return failure })
		confirm := choicePage(t, choice.entries[len(choice.entries)-1].run(t.Context(), nil))
		if confirm.title != "Emerald" || confirm.notice != body || !confirm.confirms || confirm.initialFocus != 0 ||
			confirm.entries[0].row.Title != "Cancel" || !confirm.entries[0].fresh || !confirm.entries[1].fresh {
			t.Fatalf("confirmation: %+v", confirm)
		}
		failed := choicePage(t, confirm.entries[1].run(t.Context(), nil))
		if failed.closes != 0 || failed.notice != failure.Error() || failed.entries[0].row.Title != "Cancel" {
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
			r.page(input.OK) // Recently played
			r.expect("recent")
			r.page(input.OK) // the main entry
			r.expect("checkpoints")
			press(input.Down)
			r.page(input.OK) // confirmation
			press(input.OK)  // too early, or Cancel would load the choices
			r.quiet()
			confirmable()
			r.page(input.OK) // Cancel
			r.expect("checkpoints")
			r.page(input.OK) // the remove row kept the focus
			press(input.Down)
			press(input.OK) // too early, or Remove would be sent
			r.quiet()
			confirmable()
			r.page(input.OK)
			r.expect("remove g ")
			if failure != nil {
				confirmable()
				r.page(input.OK) // still the confirmation, on Cancel
				r.expect("checkpoints")
				r.back(2)
				r.finish()
				return
			}
			r.expect("recent")
			r.frame()        // the new list, after the removal page and the old list
			r.page(input.OK) // the next entry took its place
			r.expect("checkpoints event")
			press(input.Down)
			r.page(input.OK)
			press(input.Down)
			confirmable()
			r.page(input.OK)
			r.expect("remove g event", "recent")
			x, y := theme.SectionSearchLeft+1, theme.SectionHeaderCenterY
			waitFor(t, "search focus on an empty list", func() bool {
				return screen.Snapshot(image.Rect(x, y, x+1, y+1)).RGBAAt(x, y) == theme.Focus
			})
			r.back(1)
			r.finish()
		})
	}
}
