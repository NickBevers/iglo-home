package app

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-home/internal/video"
)

var sections = home.Sections(home.Build{Version: "test", Output: "Test", Platform: "linux arm64", Go: "go"})

func TestNavigate(t *testing.T) {
	inSettings := home.View{Section: home.Settings, InPane: true}
	cases := []struct {
		name string
		from home.View
		kind input.Kind
		want home.View
	}{
		{"right moves across the cards", home.View{}, input.Right, home.View{Section: home.Music}},
		{"up stays on the buttons", home.View{}, input.Up, home.View{}},
		{"down without tiles stays", home.View{Section: home.Settings}, input.Down, home.View{Section: home.Settings}},
		{"ok on a planned section stays", home.View{Section: home.Music}, input.OK, home.View{Section: home.Music}},
		{"right moves on to Settings", home.View{Section: home.Games}, input.Right, home.View{Section: home.Settings}},
		{"ok enters settings", home.View{Section: home.Settings}, input.OK, home.View{Section: home.Settings, InPane: true}},
		{"right stays on settings", home.View{Section: home.Settings}, input.Right, home.View{Section: home.Settings}},
		{"back leaves settings", inSettings, input.Back, home.View{Section: home.Settings}},
		{"left stays inside settings", inSettings, input.Left, inSettings},
		{"back on the rail stays", home.View{Section: home.Games}, input.Back, home.View{Section: home.Games}},
		{"home returns to the start", inSettings, input.Home, home.View{}},
		{"left leaves the Settings button", home.View{Section: home.Settings}, input.Left, home.View{Section: home.Games}},
		{"play does nothing here", home.View{Section: home.Music}, input.PlayPause, home.View{Section: home.Music}},
	}
	for _, c := range cases {
		if got := navigate(c.from, c.kind, homecards.Content{}); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestHomeLeadsToTheTitleToContinue(t *testing.T) {
	content := homecards.Content{Library: homecards.Connected, Resume: []homecards.Resume{{ID: "a"}, {ID: "b"}}}
	got := navigate(home.View{Section: home.Settings, InPane: true}, input.Home, content)
	if want := (home.View{Section: homecards.FirstResume}); got != want {
		t.Fatalf("Home led to %+v, want %+v", got, want)
	}
}

// The display must end up showing the same frame as a full draw of the view
// that the keys lead to.
func TestRunPresentsEachMove(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC) }
	preferences := settingsPages(sections, Options{Phone: "http://example.test:8090"})
	cases := []struct {
		name string
		keys []input.Kind
		view settings.View
		on   bool
	}{
		{"General opens on the sidebar", nil, settings.View{}, false},
		{"Appearance toggle saves", []input.Kind{input.Right, input.OK, input.OK}, settings.View{Page: settings.Appearance, InContent: true}, true},
		{"focus moves without selecting", []input.Kind{input.Down}, settings.View{Focus: settings.Films}, false},
		{"a held Home does nothing", []input.Kind{input.Down, input.HomeHeld}, settings.View{Focus: settings.Films}, false},
		{"Games shows its service status", []input.Kind{input.Down, input.Down, input.Down, input.OK, input.Right}, settings.View{Selected: settings.Games, Focus: settings.Games}, false},
		{"Remote is under General", []input.Kind{input.Right, input.Down, input.Down, input.OK}, settings.View{Page: settings.Remote, InContent: true, EntryRow: 2}, false},
		{"Back returns to the selected General item", []input.Kind{input.Right, input.Down, input.OK, input.Back}, settings.View{InContent: true, ContentRow: 1, EntryRow: 1}, false},
	}
	drawer, err := settings.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			screen := imagedisplay.New()
			actions := make(chan input.Action, 8)
			for _, kind := range test.keys {
				actions <- input.Action{Kind: kind}
			}
			close(actions)
			path := filepath.Join(t.TempDir(), "appearance")
			pane := settingsPane{pages: preferences, look: &appearance{path: path}, now: now}
			if _, err := pane.run(t.Context(), screen, image.NewRGBA(display.Bounds()), actions, settings.General); err != nil {
				t.Fatal(err)
			}
			want := image.NewRGBA(display.Bounds())
			drawer.Draw(want, preferences, test.view, settings.AppearanceOptions{Animated: test.on}, (*playbackDefaults)(nil).screen(), now())
			if got := screen.Snapshot(display.Bounds()); !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal("the Settings frame differs from a full draw of the expected view")
			}
			if test.on {
				content, err := os.ReadFile(path)
				if err != nil || string(content) != "on\n" {
					t.Fatalf("appearance preference = %q, %v", content, err)
				}
			}
		})
	}
}

func TestIdleDimmingSettingSavesAcrossRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idle-dimming")
	for _, want := range []oledcare.Level{oledcare.Off, oledcare.Light, oledcare.Medium, oledcare.Strong} {
		idle := oledcare.New(imagedisplay.New())
		actions := make(chan input.Action, 8)
		for _, kind := range []input.Kind{input.Right, input.Right, input.Right, input.OK, input.Right, input.OK, input.Down, input.OK} {
			actions <- input.Action{Kind: kind}
		}
		close(actions)
		if err := Run(t.Context(), idle.Output(), actions, Options{IdleDisplay: idle, IdlePath: path}); err != nil {
			t.Fatal(err)
		}
		look := appearance{}
		if err := look.loadIdle(path); err != nil || *look.idle != want {
			t.Fatalf("wanted saved idle level %v, got %+v and %v", want, look, err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("idle preference mode: %v, %v", info, err)
		}
	}
}

func TestPlaybackDefaultsFromSettings(t *testing.T) {
	sections := home.Sections(home.Build{})
	path := filepath.Join(t.TempDir(), "playback-defaults.json")
	defaults, err := readPlaybackDefaults(path)
	if err != nil {
		t.Fatal(err)
	}
	actions := make(chan input.Action, 16)
	for _, kind := range []input.Kind{
		input.Right, input.Right, input.Right, input.OK,
		input.Down, input.OK, input.Right,
		input.OK, input.OK, input.Down, input.Left, input.OK,
	} {
		actions <- input.Action{Kind: kind}
	}
	close(actions)
	screen := imagedisplay.New()
	now := func() time.Time { return time.Unix(0, 0) }
	if err := run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{}, dashboardSources{}, settingsPages(sections, Options{}), defaults, nil, nil); err != nil {
		t.Fatal(err)
	}
	saved, err := readPlaybackDefaults(path)
	if err != nil {
		t.Fatal(err)
	}
	f := films{playbackDefaults: saved}
	languages, err := f.resolvePlaybackLanguages(t.Context(), languageCatalog{keys: []string{"Anime"}}, video.Item{ID: "episode", Kind: video.Episode}, video.Languages{}, nil)
	if err != nil || languages.Audio != video.Japanese || languages.Subtitles != "off" {
		t.Fatalf("reopened settings resolved to %+v, %v", languages, err)
	}
}

func TestPlaybackDefaultsConfirmAndCancel(t *testing.T) {
	for _, finish := range []input.Kind{input.OK, input.Back} {
		t.Run(string(finish), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "playback-defaults.json")
			defaults, err := readPlaybackDefaults(path)
			if err != nil {
				t.Fatal(err)
			}
			keys := []input.Kind{input.Right, input.OK, input.OK, input.Right, input.Down, input.Left, finish}
			actions := make(chan input.Action, len(keys)+1)
			for _, key := range keys {
				actions <- input.Action{Kind: key}
			}
			if finish == input.OK {
				actions <- input.Action{Kind: input.OK, Repeat: true}
			}
			close(actions)
			now := func() time.Time { return time.Unix(0, 0) }
			screen := imagedisplay.New()
			pane := settingsPane{look: &appearance{}, now: now, playback: defaults, pages: settingsPages(sections, Options{})}
			if _, err := pane.run(t.Context(), screen, image.NewRGBA(display.Bounds()), actions, settings.Films); err != nil {
				t.Fatal(err)
			}
			want := video.TrackDefaults{}
			if finish == input.OK {
				want = video.TrackDefaults{Audio: video.English, Subtitles: "off"}
			}
			saved, err := readPlaybackDefaults(path)
			if err != nil || saved.value(video.AnimePlayback) != want {
				t.Fatalf("saved %+v, want %+v (%v)", saved.value(video.AnimePlayback), want, err)
			}
			frame := image.NewRGBA(display.Bounds())
			pane.screen.Draw(frame, pane.pages, settings.View{Selected: settings.Films, Focus: settings.Films, Page: settings.PlaybackDefaults, InContent: true},
				settings.AppearanceOptions{}, saved.screen(), now())
			if !bytes.Equal(frame.Pix, screen.Snapshot(display.Bounds()).Pix) {
				t.Fatal("expected to return to the categories after leaving the editor")
			}
		})
	}
}

func TestIdleScreenSettingSavesAcrossRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idle-dimming")
	for _, want := range []bool{false, true, true, false} {
		idle := oledcare.New(imagedisplay.New())
		actions := make(chan input.Action, 16)
		var look appearance
		if err := look.loadIdle(path); err != nil {
			t.Fatal(err)
		}
		if look.deep != want {
			for _, kind := range []input.Kind{input.Right, input.Right, input.Right, input.OK, input.Right, input.OK, input.Down, input.Down, input.OK} {
				actions <- input.Action{Kind: kind}
			}
			actions <- input.Action{Kind: input.OK, Repeat: true}
		}
		close(actions)
		if err := Run(t.Context(), idle.Output(), actions, Options{IdleDisplay: idle, IdlePath: path}); err != nil {
			t.Fatal(err)
		}
		if level, deep := idle.OLEDSettings(); level != oledcare.Strong || deep != want {
			t.Fatalf("wanted Strong and dark screen %v, got %v and %v", want, level, deep)
		}
		if err := look.loadIdle(path); err != nil || look.deep != want {
			t.Fatalf("saved dark idle screen: %v, %v", look.deep, err)
		}
	}
}

func TestTVBrightnessCoalescesQuickArrowPresses(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	sent := make(chan int, 8)
	options := Options{
		TVBrightnessPath: filepath.Join(t.TempDir(), "tv-brightness"),
		SetTVBrightness: func(_ context.Context, level int) error {
			sent <- level
			return nil
		},
	}
	pane := settingsPane{pages: settingsPages(sections, options), look: &appearance{}, now: time.Now, brightness: readTVBrightness(options)}
	actions := make(chan input.Action, 16)
	press := func(keys ...input.Kind) {
		for _, kind := range keys {
			actions <- input.Action{Kind: kind}
		}
	}
	press(input.Right, input.Down, input.Down, input.Down, input.Down, input.OK)
	press(input.Left, input.Left, input.Left, input.Left, input.Left)
	done := make(chan error, 1)
	go func() {
		_, err := pane.run(ctx, imagedisplay.New(), image.NewRGBA(display.Bounds()), actions, settings.General)
		done <- err
	}()
	expect := func(want int) {
		t.Helper()
		select {
		case got := <-sent:
			if got != want {
				t.Fatalf("brightness command = %d, want %d", got, want)
			}
		case <-ctx.Done():
			t.Fatal("no brightness command")
		}
	}
	expect(25)
	press(input.Right)
	expect(30)
	press(input.Right, input.Right, input.Back)
	expect(40)
	close(actions)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(sent) != 0 || readTVBrightness(options).level != 40 {
		t.Fatalf("extra requests: %d, remembered level: %d", len(sent), readTVBrightness(options).level)
	}
}

func TestGameAutosavePreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game-autosave")
	enabled, err := readToggle(path)
	if err != nil || enabled {
		t.Fatalf("new preference is %v, %v", enabled, err)
	}
	pref := &gameAutosave{path: path}
	pane := settingsPane{pages: settingsPages(sections, Options{}), look: &appearance{}, gameAutosave: pref, now: time.Now}
	addGameAutosave(&pane.pages, pref)
	for _, want := range []bool{true, false} {
		actions := make(chan input.Action, 3)
		actions <- input.Action{Kind: input.Right}
		actions <- input.Action{Kind: input.OK}
		actions <- input.Action{Kind: input.OK, Repeat: true}
		close(actions)
		screen := imagedisplay.New()
		if _, err := pane.run(t.Context(), screen, image.NewRGBA(display.Bounds()), actions, settings.Games); err != nil {
			t.Fatal(err)
		}
		saved, err := readToggle(path)
		if err != nil || saved != want || pref.enabled != want {
			t.Fatalf("wanted %v, stored %v, current %v, error %v", want, saved, pref.enabled, err)
		}
	}
}
