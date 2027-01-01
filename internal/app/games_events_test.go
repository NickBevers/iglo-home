package app

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/eventscene"
)

type extrasFixture struct {
	gameFixture
	checkpoints []games.Checkpoint
	events      []games.Event
	eventSave   bool
	eventPoints []games.Checkpoint
	backups     []games.SaveBackup
	err         error // for all three lists
	slow        bool
	changeErr   error
	calls       chan string
	lists       chan string // one per backup list
	onEvents    func()
	busy        *atomic.Bool  // Prepare answers session_busy
	gate        chan struct{} // Prepare waits for it, and ignores a cancel
	released    chan string
}

func (f extrasFixture) wait(ctx context.Context) error {
	if f.slow {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.err
}

func (f extrasFixture) Checkpoints(ctx context.Context, _ string, save games.Save) ([]games.Checkpoint, error) {
	if save == games.EventSave {
		f.calls <- "checkpoints event"
		return f.eventPoints, f.wait(ctx)
	}
	f.calls <- "checkpoints"
	return f.checkpoints, f.wait(ctx)
}

func (f extrasFixture) Events(ctx context.Context, _ string) (games.EventList, error) {
	if f.onEvents != nil {
		f.onEvents()
	}
	return games.EventList{Events: f.events, EventSave: f.eventSave}, f.wait(ctx)
}

func (f extrasFixture) SaveBackups(ctx context.Context, _ string) ([]games.SaveBackup, error) {
	if f.lists != nil {
		f.lists <- "list"
	}
	return f.backups, f.wait(ctx)
}

func (f extrasFixture) PreviewEvent(_ context.Context, game, event string) (games.EventPreview, error) {
	f.calls <- "preview " + game + " " + event
	// Like the real catalog, which takes both titles from one place.
	title := "Ticket"
	for _, known := range f.events {
		if known.ID == event {
			title = known.Title
		}
	}
	return games.EventPreview{Digest: "digest", Title: title, Changes: []string{"Adds " + title + "."}, Collect: "Ask at the harbor."}, nil
}

func (f extrasFixture) ApplyEvent(_ context.Context, game, event, digest string) (string, error) {
	f.calls <- "apply " + game + " " + event + " " + digest
	return "Ask at the harbor.", f.changeErr
}

func (f extrasFixture) RestoreBackup(_ context.Context, game, backup string) error {
	f.calls <- "restore " + game + " " + backup
	return f.changeErr
}

func (f extrasFixture) Prepare(_ context.Context, id, _ string, options games.LaunchOptions) (games.Launch, error) {
	save := "plain"
	if options.AutoSave {
		save = "auto"
	}
	call := "launch " + id + " " + save + " " + options.CheckpointID
	if options.Save != games.MainSave {
		call += " " + string(options.Save)
	}
	f.calls <- call
	if f.gate != nil {
		<-f.gate
	}
	if f.busy != nil && f.busy.Load() {
		return games.Launch{}, games.ErrSessionBusy
	}
	return games.Launch{ID: "prepared", App: "Game session"}, nil
}

func (f extrasFixture) Cancel(_ context.Context, id string) error {
	if f.released != nil {
		f.released <- id
	}
	return nil
}

var testNow = time.Date(2026, 12, 31, 12, 0, 0, 0, time.FixedZone("test", 3600))

func testExtras() extrasFixture {
	return extrasFixture{calls: make(chan string, 100), lists: make(chan string, 100)}
}

func testGames(t *testing.T, f extrasFixture) gamesScreen {
	t.Helper()
	client, err := games.New(games.Options{Host: "wolf", Executable: "true", Handoff: func(func() error) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	return gamesScreen{client: client, catalog: f, autosave: &gameAutosave{enabled: true}, turn: make(gameTurn, 1), now: func() time.Time { return testNow }}
}

// lookUp runs the choice of a game up to the page it loads.
func lookUp(t *testing.T, g gamesScreen, game games.Game) catalogPage {
	t.Helper()
	var next openPage
	if err := g.choose(game, games.MainSave, nil, nil); !errors.As(err, &next) || next.title != game.Title {
		t.Fatal("no lookup", err)
	}
	page, err := next.loader(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func (f extrasFixture) sent() (calls []string) {
	for len(f.calls) > 0 {
		calls = append(calls, <-f.calls)
	}
	return calls
}

// Without anything else to choose the page still waits for OK.
func TestGameWithoutChoicesWaits(t *testing.T) {
	point := games.Checkpoint{ID: "c", Kind: "auto", Created: testNow}
	for name, test := range map[string]struct {
		system, want string
		change       func(*extrasFixture)
	}{
		"nothing":      {"gba", "launch g auto ", func(*extrasFixture) {}},
		"incompatible": {"gba", "launch g auto ", func(f *extrasFixture) { f.checkpoints = []games.Checkpoint{point} }},
		"gamecube":     {"gc", "launch g plain ", func(*extrasFixture) {}},
		"old catalog":  {"gba", "launch g auto ", func(f *extrasFixture) { f.err = games.ErrNoRoute }},
		"failed":       {"snes", "launch g auto ", func(f *extrasFixture) { f.err = errors.New("Checkpoints are not available") }},
		"slow":         {"gba", "launch g auto ", func(f *extrasFixture) { f.slow = true }},
	} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			test.change(&f)
			g := testGames(t, f)
			g.limit = 50 * time.Millisecond
			page := lookUp(t, g, games.Game{ID: "g", SystemID: test.system})
			if len(page.entries) != 1 || page.entries[0].key != "save" {
				t.Fatalf("cards %+v", page.entries)
			}
			if err := playNow(t.Context(), nil, page.entries[0].start); err != nil {
				t.Fatal(err)
			}
			want := []string{"checkpoints", test.want}
			if test.system == "gc" {
				want = want[1:]
			}
			if calls := f.sent(); !slices.Equal(calls, want) {
				t.Errorf("calls %q, want %q", calls, want)
			}
		})
	}
}

// testClient is a real catalog client that trusts the test server.
func testClient(t *testing.T, server *httptest.Server) games.Catalog {
	t.Helper()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := games.NewCatalog(server.URL, "token", ca)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

// A real client against a catalog that only knows the old routes.
func TestGameLaunchOnOldCatalog(t *testing.T) {
	bodies := make(chan map[string]any, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/gaming/tv/v1/launches":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			bodies <- body
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"id":"l","app":"Game session"}`)
		case "DELETE /api/gaming/tv/v1/launches/l":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	g := testGames(t, testExtras())
	g.catalog = testClient(t, server)
	page := lookUp(t, g, games.Game{ID: "g", SystemID: "gba"})
	if err := playNow(t.Context(), nil, page.entries[0].start); err != nil {
		t.Fatal(err)
	}
	body := <-bodies
	if len(body) != 3 || body["auto_save"] != true || body["game_id"] != "g" || body["request_id"] == "" {
		t.Errorf("launch body %v", body)
	}
}

func TestGameStartList(t *testing.T) {
	f := testExtras()
	long := strings.Repeat("Long name ", 4)
	f.checkpoints = []games.Checkpoint{
		{ID: "new", Kind: "auto", Created: testNow.Add(-time.Hour).UTC(), Compatible: true},
		{ID: "named", Kind: "manual", Name: long, Created: testNow.Add(-24 * time.Hour), Compatible: true},
		{ID: "old-auto", Kind: "auto", Created: testNow, Compatible: true},
		{ID: "other-core", Kind: "manual", Name: "Hidden", Created: testNow},
		{ID: "plain", Kind: "manual", Created: testNow.Add(-48 * time.Hour), Compatible: true},
	}
	cards := func(page catalogPage) (rows []string) {
		for i, entry := range page.entries {
			rows = append(rows, entry.row.Title+"|"+entry.row.Detail)
			if item := page.game.Items[i]; item.Name != entry.row.Title || item.Detail != entry.row.Detail || !entry.fresh {
				t.Errorf("the card says %+v, the entry %+v", item, entry.row)
			}
		}
		return rows
	}
	emerald := games.Game{ID: "g", SystemID: "gba", Title: "Emerald"}
	rows := func(f extrasFixture) []string {
		t.Helper()
		return cards(lookUp(t, testGames(t, f), emerald))
	}
	// The newest of both kinds is the latest.
	if got := rows(f); !slices.Equal(got, []string{"Start|From your in-game save", "Checkpoints|Latest today 11:00"}) {
		t.Fatalf("rows %q", got)
	}
	list, err := testGames(t, f).visiting(emerald, nil).points(emerald, games.MainSave)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Latest checkpoint|Today 11:00", long + "|Yesterday 12:00", "Checkpoint|29 Dec 12:00"}
	if got := cards(list); !slices.Equal(got, want) || list.game.Detail != "Choose where to continue" {
		t.Fatalf("rows %q", got)
	}
	f.checkpoints, f.events = nil, []games.Event{{ID: "e", Title: "Ticket"}}
	f.backups = []games.SaveBackup{{ID: "b", Created: testNow, Reason: "event"}}
	if got := rows(f); !slices.Equal(got, []string{"Start|From your in-game save", "Events|1 to choose from", "Save backups|1 copy of your event save"}) {
		t.Fatalf("rows %q", got)
	}
	// An existing event save alone also gives a choice, right after the main one.
	f.events, f.backups, f.eventSave = nil, nil, true
	if got := rows(f); !slices.Equal(got, []string{"Start|From your in-game save", "Event save|The copy that gets the gifts"}) {
		t.Fatalf("rows %q", got)
	}
	f.checkpoints = []games.Checkpoint{{ID: "m", Kind: "auto", Created: testNow, Compatible: true}}
	f.events = []games.Event{{ID: "e", Title: "Ticket"}, {ID: "f", Title: "Map"}}
	f.backups = []games.SaveBackup{{ID: "b", Created: testNow, Reason: "event"}, {ID: "c", Created: testNow, Reason: "event"}}
	if got := rows(f); !slices.Equal(got, []string{"Start|From your in-game save", "Checkpoints|Latest today 12:00", "Event save|The copy that gets the gifts",
		"Events|2 to choose from", "Save backups|2 copies of your event save"}) {
		t.Fatalf("rows %q", got)
	}
}

func TestGameEventSave(t *testing.T) {
	f := testExtras()
	f.eventSave = true
	f.checkpoints = []games.Checkpoint{{ID: "main", Kind: "auto", Created: testNow, Compatible: true}}
	r := startExtras(t, f)
	// A key that is older than the page on screen does not count.
	page := func(key input.Kind) {
		t.Helper()
		eventRun{extrasRun: r}.rest()
		r.page(key)
	}
	page(input.OK)
	r.expect("checkpoints")
	r.move(input.Right, input.Right)
	// It has no checkpoints of its own, and still waits for OK.
	page(input.OK)
	r.expect("checkpoints event")
	r.quiet()
	page(input.OK)
	r.expect("launch g auto  event", "checkpoints event")
	page(input.Back)
	r.expect("checkpoints")
	r.back(1)
	r.finish()

	f = testExtras()
	f.eventSave = true
	f.checkpoints = []games.Checkpoint{{ID: "main", Kind: "auto", Created: testNow, Compatible: true}}
	f.eventPoints = []games.Checkpoint{{ID: "gift", Kind: "manual", Created: testNow, Compatible: true}}
	r = startExtras(t, f)
	page(input.OK)
	r.expect("checkpoints")
	r.move(input.Right, input.Right)
	page(input.OK)
	r.expect("checkpoints event")
	page(input.OK)
	r.expect("launch g auto  event", "checkpoints event")
	r.move(input.Right)
	page(input.OK) // its own checkpoints
	r.expect("checkpoints event")
	page(input.OK)
	r.expect("launch g auto gift event", "checkpoints event")
	page(input.Back)
	r.expect("checkpoints event")
	// Back reaches the main save, which has only main checkpoints.
	page(input.Back)
	r.expect("checkpoints")
	r.move(input.Left)
	page(input.OK)
	r.expect("checkpoints")
	page(input.OK)
	r.expect("launch g auto main", "checkpoints")
	page(input.Back)
	r.expect("checkpoints")
	r.back(1)
	r.finish()
}

type extrasRun struct {
	t       *testing.T
	screen  *catalogPaintDisplay
	actions chan input.Action
	done    chan error
	calls   chan string
}

// startExtras runs the catalogue on a page that holds one game.
func startExtras(t *testing.T, f extrasFixture) extrasRun {
	t.Helper()
	return startGames(t, testGames(t, f), f, make(chan input.Action, 20))
}

func startGames(t *testing.T, g gamesScreen, f extrasFixture, actions chan input.Action) extrasRun {
	t.Helper()
	root := func(context.Context) (catalogPage, error) {
		entry := command("Emerald", func(context.Context, <-chan input.Action) error {
			return g.choose(games.Game{ID: "g", SystemID: "gba", Title: "Emerald"}, games.MainSave, nil, nil)
		})
		entry.keepPage = true
		return catalogPage{title: "Games", entries: []catalogEntry{entry}}, nil
	}
	r := extrasRun{t: t, screen: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)},
		actions: actions, done: make(chan error, 1), calls: f.calls}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	go func() {
		_, err := (catalogContext{display: r.screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions}).run(ctx, "Games", root)
		r.done <- err
	}()
	r.screen.waitForPage(t)
	return r
}

// frame waits for one full redraw.
func (r extrasRun) frame() {
	r.t.Helper()
	select {
	case <-r.screen.fullFrames:
	case <-time.After(3 * time.Second):
		r.t.Fatal("missing frame")
	}
}

// quiet fails if a change is sent after all.
func (r extrasRun) quiet() {
	r.t.Helper()
	select {
	case call := <-r.calls:
		r.t.Fatal("sent", call)
	case <-time.After(200 * time.Millisecond):
	}
}

// press sends a key that redraws the page once and must send nothing.
func (r extrasRun) press(action input.Action) {
	r.t.Helper()
	r.actions <- action
	r.frame()
	r.quiet()
}

// move presses arrows, which draw no full page.
func (r extrasRun) move(keys ...input.Kind) {
	for _, key := range keys {
		r.actions <- input.Action{Kind: key}
	}
}

// page presses a key and waits for the next page to load.
func (r extrasRun) page(key input.Kind) {
	r.t.Helper()
	r.actions <- input.Action{Kind: key}
	r.screen.waitForPage(r.t)
}

func (r extrasRun) back(levels int) {
	r.t.Helper()
	for range levels {
		r.actions <- input.Action{Kind: input.Back}
		select {
		case <-r.screen.fullFrames:
		case err := <-r.done:
			r.t.Fatal("left too early", err)
		case <-time.After(3 * time.Second):
			r.t.Fatal("missing frame")
		}
	}
}

func (r extrasRun) expect(calls ...string) {
	r.t.Helper()
	for _, call := range calls {
		assertReceived(r.t, r.calls, call)
	}
}

func (r extrasRun) finish() {
	r.t.Helper()
	r.actions <- input.Action{Kind: input.Back}
	select {
	case err := <-r.done:
		if err != nil {
			r.t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		r.t.Fatal("Back did not leave the root")
	}
	if len(r.calls) != 0 {
		r.t.Error("extra call", <-r.calls)
	}
}

func TestGameCheckpointLaunch(t *testing.T) {
	f := testExtras()
	f.checkpoints = []games.Checkpoint{{ID: "c", Kind: "auto", Created: testNow, Compatible: true}}
	r := startVisit(t, f, f, visitOptions{})
	r.rest()
	r.page(input.OK)
	r.expect("checkpoints")
	// Start has the focus. The page loads again after each launch.
	r.page(input.OK)
	r.expect("launch g auto ", "checkpoints")
	r.startCard(inGame)
	r.rest()
	r.tap(input.Right)
	r.page(input.OK) // the checkpoints
	r.expect("checkpoints")
	r.rest()
	for range 2 {
		r.page(input.OK)
		r.expect("launch g auto c", "checkpoints")
		r.focusOnRow(0)
		r.rest()
	}
	r.page(input.Back)
	r.expect("checkpoints")
	r.back(1)
	// The game has the focus again.
	r.page(input.OK)
	r.expect("checkpoints")
	r.back(1)
	r.finish()
}

func TestGameEventAndRestore(t *testing.T) {
	for name, changeErr := range map[string]error{
		"done":      nil,
		"duplicate": errors.New("This save already has this gift"),
		"busy":      games.ErrSessionBusy,
		"changed":   errors.New("The save changed. Open the preview again."),
	} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			f.changeErr = changeErr
			f.events = []games.Event{{ID: "e", Title: "Ticket", Detail: "Gift"}}
			f.backups = []games.SaveBackup{{ID: "b", Created: testNow, Reason: "restore"}}
			r := startExtras(t, f)
			r.page(input.OK)
			r.expect("checkpoints")
			r.move(input.Right)
			r.page(input.OK) // events
			r.page(input.OK) // preview
			r.expect("preview g e")
			// Neither Right nor a held OK may confirm.
			confirmable()
			r.actions <- input.Action{Kind: input.Right} // nothing to draw
			r.press(input.Action{Kind: input.OK, Repeat: true})
			r.page(input.OK) // apply, then the note
			r.expect("apply g e digest")
			// Done returns to the events, which load again.
			confirmable()
			r.page(input.OK)
			r.page(input.OK)
			r.expect("preview g e")
			r.back(1) // preview
			r.page(input.Back)
			r.expect("checkpoints")
			r.move(input.Right)
			r.page(input.OK)                      // backups
			r.press(input.Action{Kind: input.OK}) // the question is there at once
			confirmable()
			r.move(input.Right) // Cancel has the focus
			r.press(input.Action{Kind: input.OK, Repeat: true})
			r.page(input.OK) // restore, then the note
			r.expect("restore g b")
			for len(f.lists) > 0 {
				<-f.lists
			}
			r.page(input.Back) // the backups load again
			assertReceived(t, f.lists, "list")
			r.press(input.Action{Kind: input.OK})
			confirmable()
			r.move(input.Right)
			r.page(input.OK) // restore, then the note
			r.expect("restore g b")
			for len(f.lists) > 0 {
				<-f.lists
			}
			confirmable()
			r.page(input.OK) // Done
			assertReceived(t, f.lists, "list")
			r.page(input.Back)
			r.expect("checkpoints")
			r.back(1) // start list
			r.finish()
		})
	}
}

func TestGameLookupCancels(t *testing.T) {
	for name, key := range map[string]input.Kind{"back": input.Back, "home": input.Home} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			f.slow = true
			g := testGames(t, f)
			g.limit = time.Minute
			r := startGames(t, g, f, make(chan input.Action, 20))
			r.actions <- input.Action{Kind: input.OK}
			r.frame() // loading
			r.expect("checkpoints")
			r.actions <- input.Action{Kind: key}
			if key == input.Home {
				select {
				case <-r.done:
				case <-time.After(3 * time.Second):
					t.Fatal("Home waits for the lookup")
				}
				r.quiet()
				return
			}
			r.frame()
			r.quiet()
			r.finish()
		})
	}
}

// Back is already queued when the answer arrives. Repeat, since either could
// be read first.
func TestGameNeverStartsAfterBack(t *testing.T) {
	for range 20 {
		f := testExtras()
		actions := make(chan input.Action, 20)
		f.onEvents = func() { actions <- input.Action{Kind: input.Back} }
		r := startGames(t, testGames(t, f), f, actions)
		r.actions <- input.Action{Kind: input.OK}
		r.frame() // loading
		r.frame() // back on the game
		r.expect("checkpoints")
		r.finish()
	}
}

// Rows move between loads. Focus stays on its entry, or goes to the first.
func TestGameListKeepsFocus(t *testing.T) {
	for name, gone := range map[string]bool{"moved": false, "gone": true} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			f.events = []games.Event{{ID: "e", Title: "Ticket"}}
			var loads atomic.Int32
			catalog := &changingList{extrasFixture: f, change: func() games.EventList {
				list := games.EventList{Events: f.events}
				if loads.Add(1) > 1 {
					list.EventSave = true // a new card before Events
					if gone {
						list.Events = nil
					}
				}
				return list
			}}
			g := testGames(t, f)
			g.catalog = catalog
			r := startGames(t, g, f, make(chan input.Action, 20))
			r.page(input.OK)
			r.expect("checkpoints")
			r.move(input.Right)
			r.page(input.OK) // events
			r.page(input.Back)
			r.expect("checkpoints")
			if gone {
				r.page(input.OK) // Start
				r.expect("launch g auto ", "checkpoints")
			} else {
				r.page(input.OK) // still Events
			}
			r.back(1)
		})
	}
}

type changingList struct {
	extrasFixture
	change func() games.EventList
}

func (f *changingList) Events(context.Context, string) (games.EventList, error) {
	return f.change(), nil
}

func TestLongestPreviewFits(t *testing.T) {
	// Four changes of 100 characters and 120 for where to collect.
	sentence := func(n int) string { return strings.Repeat("Adds one rare gift ticket to your bag. ", 4)[:n-1] + "." }
	f := testExtras()
	g := testGames(t, f)
	preview := games.EventPreview{Title: strings.Repeat("Ticket ", 8) + "Gift", Collect: sentence(120),
		Changes: []string{sentence(100), sentence(100), sentence(100), sentence(100)}}
	g.catalog = longPreview{f, preview}
	page, err := g.preview(games.Game{ID: "g"}, eventscene.State{Events: []eventscene.Event{{ID: "e", Title: preview.Title}}}, nil)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(page.scene.Lines, preview.Changes) || page.scene.Collect != preview.Collect {
		t.Fatal("the dialog misses a change or where to collect")
	}
	screen, err := eventscene.New()
	if err != nil {
		t.Fatal(err)
	}
	if !screen.Fits(eventscene.View{State: *page.scene}) {
		t.Fatal("the dialog clips its text")
	}
}

type longPreview struct {
	extrasFixture
	preview games.EventPreview
}

func (f longPreview) PreviewEvent(context.Context, string, string) (games.EventPreview, error) {
	return f.preview, nil
}

// Up used to move to the header, where Back only left the header.
func TestGameLookupTakesNoOtherKeys(t *testing.T) {
	f := testExtras()
	f.slow = true
	g := testGames(t, f)
	g.limit = 300 * time.Millisecond
	r := startGames(t, g, f, make(chan input.Action, 20))
	r.actions <- input.Action{Kind: input.OK}
	r.frame() // loading
	r.expect("checkpoints")
	r.actions <- input.Action{Kind: input.Up}
	r.actions <- input.Action{Kind: input.Back}
	r.frame() // back on the game
	time.Sleep(2 * g.limit)
	r.quiet()
	r.finish()
}

// Back and Home give up a game until Moonlight has the screen. The reservation
// that comes after that is cancelled.
func TestGameBackWhilePreparing(t *testing.T) {
	for name, test := range map[string]struct {
		key    input.Action
		queued bool // the reply is ready before the key is read
		starts bool
	}{
		"back":              {key: input.Action{Kind: input.Back}},
		"stop":              {key: input.Action{Kind: input.Stop}},
		"home":              {key: input.Action{Kind: input.Home}},
		"controller button": {key: input.Action{Kind: input.Home, Source: input.ControllerMode}, starts: true},
		"held home":         {key: input.Action{Kind: input.HomeHeld, Source: input.ControllerMode}},
		"queued held home":  {key: input.Action{Kind: input.HomeHeld, Source: input.ControllerMode}, queued: true},
		"queued back":       {key: input.Action{Kind: input.Back}, queued: true},
		"queued home":       {key: input.Action{Kind: input.Home}, queued: true},
	} {
		t.Run(name, func(t *testing.T) {
			for range 5 {
				f := testExtras()
				f.gate, f.released = make(chan struct{}), make(chan string, 1)
				g := testGames(t, f)
				var streamed atomic.Bool
				client, err := games.New(games.Options{Host: "wolf", Executable: "true",
					Handoff: func(func() error) error { streamed.Store(true); return nil }})
				if err != nil {
					t.Fatal(err)
				}
				g.client = client
				r := startVisit(t, f, f, visitOptions{games: &g})
				r.page(input.OK)
				r.expect("checkpoints")
				r.rest()
				r.ok()
				r.expect("launch g auto ")
				if test.queued {
					// So many keys sit in front that the reply overtakes this one.
					for range 90 {
						r.actions <- input.Action{Kind: input.OK}
					}
				}
				r.actions <- test.key
				if !test.queued {
					waitFor(t, "the key to be read", func() bool { return len(r.actions) == 0 })
				}
				close(f.gate)
				if (test.key.Kind == input.Home || test.key.Kind == input.HomeHeld) && !test.starts {
					r.left(true)
				} else {
					r.expect("checkpoints") // the page of the game again
				}
				assertReceived(t, f.released, "prepared")
				if streamed.Load() != test.starts {
					t.Fatalf("streamed %v after %s", streamed.Load(), name)
				}
			}
		})
	}
}

// Once there is a picture, Back belongs to the game, except on the TV remote.
// Before that it ends it.
func TestGameBackWhileStreaming(t *testing.T) {
	for name, test := range map[string]struct {
		covered bool
		source  input.Source
		stops   bool
		leads   error
	}{
		"picture":                {covered: true},
		"no picture yet":         {stops: true},
		"remote, picture":        {covered: true, source: input.CEC, stops: true, leads: errToGame},
		"remote, no picture yet": {source: input.CEC, stops: true},
	} {
		t.Run(name, func(t *testing.T) {
			g := testGames(t, testExtras())
			streaming, end := make(chan struct{}), make(chan struct{})
			var stopped error
			client, err := games.New(games.Options{Host: "wolf", Executable: "true", StreamHandoff: func(picture display.Picture, run func() error) error {
				if test.covered {
					picture.Covered()
				}
				close(streaming)
				<-end
				stopped = run()
				return stopped
			}})
			if err != nil {
				t.Fatal(err)
			}
			g.client = client
			actions := make(chan input.Action, 4)
			done := make(chan error, 1)
			go func() { done <- playNow(t.Context(), actions, plainStart(g, "g")) }()
			<-streaming
			actions <- input.Action{Kind: input.Back, Source: test.source}
			actions <- input.Action{Kind: input.Back, Source: test.source, Repeat: true}
			waitFor(t, "the keys to be read", func() bool { return len(actions) == 0 })
			time.Sleep(20 * time.Millisecond)
			close(end)
			if err := <-done; err != test.leads || (stopped != nil) != test.stops {
				t.Fatal(err, stopped)
			}
		})
	}
}

func TestGameTileNeedsFreshOK(t *testing.T) {
	held := input.Action{Kind: input.OK, Repeat: true}
	for name, listed := range map[string]bool{"direct": false, "list": true} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			f.queries = make(chan string, 10)
			if listed {
				f.eventSave = true
				f.checkpoints = []games.Checkpoint{{ID: "c", Kind: "auto", Created: testNow, Compatible: true}}
			}
			g := testGames(t, f)
			r := extrasRun{t: t, screen: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)},
				actions: make(chan input.Action, 20), done: make(chan error, 1), calls: f.calls}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			go func() {
				_, err := (catalogContext{display: r.screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions}).
					run(ctx, "Games", (gameLibrary{gamesScreen: g}).list("gba", "", ""))
				r.done <- err
			}()
			r.screen.waitForPage(t)
			r.press(held)
			r.page(input.OK)
			if !listed {
				r.expect("checkpoints")
				r.press(held) // Start
				r.page(input.OK)
				r.expect("launch first auto ", "checkpoints")
				r.press(held) // back from the session
				r.back(1)
				r.finish()
				return
			}
			r.expect("checkpoints")
			r.press(held) // Start
			r.move(input.Right)
			r.press(held) // Checkpoints
			r.move(input.Right)
			r.press(held) // Event save
			r.back(1)
			r.finish()
		})
	}
}

func TestGameRestoreHoldsBack(t *testing.T) {
	f := testExtras()
	f.backups = []games.SaveBackup{{ID: "b", Created: testNow, Reason: "event"}}
	held := &slowRestore{extrasFixture: f, end: make(chan struct{})}
	g := testGames(t, f)
	g.catalog = held
	r := startGames(t, g, f, make(chan input.Action, 20))
	r.page(input.OK)
	r.expect("checkpoints")
	r.move(input.Right)
	r.page(input.OK) // backups
	r.press(input.Action{Kind: input.OK})
	confirmable()
	r.move(input.Right) // Restore
	r.actions <- input.Action{Kind: input.OK}
	r.frame() // loading
	r.expect("restore g b")
	for len(f.lists) > 0 {
		<-f.lists
	}
	r.actions <- input.Action{Kind: input.Back}
	select {
	case <-f.lists:
		t.Fatal("listed before the restore finished")
	case <-time.After(200 * time.Millisecond):
	}
	close(held.end)
	r.frame() // the note
	r.page(input.Back)
	assertReceived(t, f.lists, "list")
}

type slowRestore struct {
	extrasFixture
	end chan struct{}
}

func (f *slowRestore) RestoreBackup(ctx context.Context, game, backup string) error {
	f.calls <- "restore " + game + " " + backup
	<-f.end
	return nil
}

// A checkpoint may have any ID, also the name of another row.
func TestGameCheckpointKeys(t *testing.T) {
	var points []games.Checkpoint
	for _, id := range []string{"events", "backups", "latest", "save", "event-save", "retry"} {
		points = append(points, games.Checkpoint{ID: id, Kind: "manual", Created: testNow, Compatible: true})
	}
	points = append(points, games.Checkpoint{ID: "auto", Kind: "auto", Created: testNow, Compatible: true})
	page := testGames(t, testExtras()).visiting(mainEntry, nil).pointsPage(mainEntry, games.MainSave, points)
	seen := map[string]bool{}
	for _, entry := range page.entries {
		if seen[entry.key] {
			t.Error("two rows named", entry.key)
		}
		seen[entry.key] = true
	}
}

// The host reserves before it answers, so a lost reply would keep the session.
func TestGameBackKeepsTheReservation(t *testing.T) {
	reserved, answer, released := make(chan struct{}), make(chan struct{}), make(chan string, 4)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			released <- r.URL.Path
			w.WriteHeader(http.StatusNoContent)
			return
		}
		io.Copy(io.Discard, r.Body)
		close(reserved)
		<-answer
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":"l","app":"Game session"}`)
	}))
	defer server.Close()
	g := testGames(t, testExtras())
	g.catalog = testClient(t, server)
	var streamed atomic.Bool
	client, err := games.New(games.Options{Host: "wolf", Executable: "true",
		Handoff: func(func() error) error { streamed.Store(true); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	g.client = client
	held := plainStart(g, "g").reserve(t.Context())
	<-reserved
	held.abandon() // it does not wait for the reply
	close(answer)
	assertReceived(t, released, "/api/gaming/tv/v1/launches/l")
	time.Sleep(100 * time.Millisecond)
	if streamed.Load() || len(released) != 0 {
		t.Fatal("streamed or released twice")
	}
}

// confirmable waits until a confirm page takes OK.
func confirmable() { time.Sleep(confirmDelay + 50*time.Millisecond) }

// pressOnShow presses keys and OK while a chosen frame is still being painted.
// The frame that the first key asks for then stalls for longer than the confirm
// delay.
type pressOnShow struct {
	*catalogPaintDisplay
	after   atomic.Int32
	actions chan input.Action
	keys    []input.Kind
}

func (d *pressOnShow) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	if d.after.Load() == 0 || len(regions) == 1 && regions[0] == display.Bounds() {
		switch d.after.Add(-1) {
		case 0:
			for _, key := range d.keys {
				d.actions <- input.Action{Kind: key}.Now()
			}
			d.actions <- input.Action{Kind: input.OK}.Now()
			time.Sleep(50 * time.Millisecond)
		case -1:
			time.Sleep(confirmDelay + 100*time.Millisecond)
		}
	}
	return d.catalogPaintDisplay.Present(frame, regions...)
}

func TestGameQueuedOKDoesNotConfirm(t *testing.T) {
	t.Run("oled", func(t *testing.T) { testQueuedOK(t, true) })
	t.Run("plain", func(t *testing.T) { testQueuedOK(t, false) })
}

func testQueuedOK(t *testing.T, filter bool) {
	for name, want := range map[string]string{"apply": "apply g e digest", "restore": "restore g b"} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			if name == "apply" {
				f.events = []games.Event{{ID: "e", Title: "Ticket"}}
			} else {
				f.backups = []games.SaveBackup{{ID: "b", Created: testNow, Reason: "event"}}
			}
			g := testGames(t, f)
			screen := &pressOnShow{catalogPaintDisplay: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 100)},
				actions: make(chan input.Action, 20), keys: []input.Kind{input.Right}}
			if name == "apply" {
				// Only a moved focus draws a frame in the event dialog.
				screen.keys = []input.Kind{input.Left, input.Right}
			}
			r := extrasRun{t: t, screen: screen.catalogPaintDisplay, actions: screen.actions, done: make(chan error, 1), calls: f.calls}
			root := func(context.Context) (catalogPage, error) {
				entry := command("Emerald", func(context.Context, <-chan input.Action) error {
					return g.choose(games.Game{ID: "g", SystemID: "gba", Title: "Emerald"}, games.MainSave, nil, nil)
				})
				return catalogPage{title: "Games", entries: []catalogEntry{entry}}, nil
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			// The TV can put this filter between the remote and the catalog.
			var shown display.Display = screen
			actions := (<-chan input.Action)(r.actions)
			if filter {
				care, filtered := oledcare.New(screen), make(chan input.Action, 32)
				go care.Filter(ctx, actions, filtered)
				shown, actions = care, filtered
			}
			go func() {
				_, err := (catalogContext{display: shown, frame: image.NewRGBA(display.Bounds()), actions: actions}).run(ctx, "Games", root)
				r.done <- err
			}()
			r.screen.waitForPage(t)
			r.page(input.OK) // start list
			r.expect("checkpoints")
			r.move(input.Right)
			r.page(input.OK) // events or backups
			if name == "apply" {
				screen.after.Store(2) // loading, then the confirm page
				r.page(input.OK)
				r.expect("preview g e")
			} else {
				screen.after.Store(1) // the question is there at once
				r.actions <- input.Action{Kind: input.OK}
				r.frame()
			}
			time.Sleep(confirmDelay + 100*time.Millisecond) // the stalled buttons
			r.quiet()
			if name == "restore" {
				// The arrow came too early as well, so Cancel still has the focus.
				r.actions <- input.Action{Kind: input.OK}.Now()
				r.frame()
				r.quiet()
				for len(r.screen.fullFrames) > 0 { // the wait starts at the question itself
					<-r.screen.fullFrames
				}
				r.actions <- input.Action{Kind: input.OK}.Now()
				r.frame()
				confirmable()
				r.actions <- input.Action{Kind: input.Right}.Now()
			}
			r.actions <- input.Action{Kind: input.OK}.Now()
			r.screen.waitForPage(t)
			r.expect(want)
			r.quiet()
		})
	}
}

// listedLater has nothing to choose from until a checkpoint appears.
type listedLater struct {
	extrasFixture
	listed *atomic.Bool
}

func (f listedLater) Checkpoints(context.Context, string, games.Save) ([]games.Checkpoint, error) {
	f.calls <- "checkpoints"
	if !f.listed.Load() {
		return nil, nil
	}
	return []games.Checkpoint{{ID: "c", Kind: "auto", Created: testNow, Compatible: true}}, nil
}

func TestGameListShowsNoOldLaunchError(t *testing.T) {
	f := testExtras()
	f.busy = new(atomic.Bool)
	f.busy.Store(true)
	later := listedLater{f, new(atomic.Bool)}
	g := testGames(t, f)
	g.catalog = later
	r := startGames(t, g, f, make(chan input.Action, 20))
	notice := func() []byte {
		return r.screen.Snapshot(image.Rect(theme.Left, theme.BrowserNoticeY-theme.StatusSize, theme.Right, theme.BrowserRowsY)).Pix
	}
	plain := notice()
	r.page(input.OK)
	r.expect("checkpoints")
	r.actions <- input.Action{Kind: input.OK} // Start fails
	r.expect("launch g auto ")
	r.quiet()
	r.actions <- input.Action{Kind: input.Back}
	r.expect("checkpoints")
	r.quiet()
	for len(r.screen.fullFrames) > 0 {
		<-r.screen.fullFrames
	}
	r.press(input.Action{Kind: input.Back})
	if !bytes.Equal(notice(), plain) {
		t.Fatal("the launch error follows to the list")
	}
	f.busy.Store(false)
	later.listed.Store(true)
	r.page(input.OK)
	r.expect("checkpoints")
	r.page(input.OK) // Start
	r.expect("launch g auto ", "checkpoints")
	r.quiet()
	for len(r.screen.fullFrames) > 0 {
		<-r.screen.fullFrames
	}
	r.back(1)
	if !bytes.Equal(notice(), plain) {
		t.Fatal("the old launch error stays")
	}
}

// playNow does what the page does with a start, without the page.
func playNow(ctx context.Context, actions <-chan input.Action, start *gameStart) error {
	reply := <-start.reserve(ctx).done
	if reply.err != nil {
		return reply.err
	}
	return start.play(ctx, actions, reply.launch, display.Picture{})
}

func plainStart(g gamesScreen, id string) *gameStart {
	game := games.Game{ID: id}
	return &gameStart{g: g.visiting(game, nil), game: game, options: func() games.LaunchOptions { return games.LaunchOptions{} }}
}
