package app

import (
	"bytes"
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
		{"up focuses settings", home.View{}, input.Up, home.View{Section: home.Settings}},
		{"down from settings focuses games", home.View{Section: home.Settings}, input.Down, home.View{Section: home.Games}},
		{"ok on a planned section stays", home.View{Section: home.Music}, input.OK, home.View{Section: home.Music}},
		{"right on a planned section stays", home.View{Section: home.Games}, input.Right, home.View{Section: home.Games}},
		{"ok enters settings", home.View{Section: home.Settings}, input.OK, home.View{Section: home.Settings, InPane: true}},
		{"right stays on settings", home.View{Section: home.Settings}, input.Right, home.View{Section: home.Settings}},
		{"back leaves settings", inSettings, input.Back, home.View{Section: home.Settings}},
		{"left stays inside settings", inSettings, input.Left, inSettings},
		{"back on the rail stays", home.View{Section: home.Games}, input.Back, home.View{Section: home.Games}},
		{"home returns to the start", inSettings, input.Home, home.View{}},
		{"down leaves the Settings card", home.View{Section: home.Settings}, input.Down, home.View{Section: home.Games}},
		{"play does nothing here", home.View{Section: home.Music}, input.PlayPause, home.View{Section: home.Music}},
	}
	for _, c := range cases {
		if got := navigate(c.from, c.kind, homecards.Content{}); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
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
		{"Appearance opens on the toggle", nil, settings.View{InContent: true}, false},
		{"Appearance toggle saves", []input.Kind{input.OK}, settings.View{InContent: true}, true},
		{"focus moves without selecting", []input.Kind{input.Up, input.Right}, settings.View{Focus: settings.Display}, false},
		{"selecting Display leaves focus on the tab", []input.Kind{input.Up, input.Right, input.OK, input.Down}, settings.View{Selected: settings.Display, Focus: settings.Display}, false},
		{"selecting Remote shows the phone URL", []input.Kind{input.Up, input.Right, input.Right, input.OK}, settings.View{Selected: settings.Remote, Focus: settings.Remote}, false},
	}
	drawer, err := settings.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			screen := imagedisplay.New()
			actions := make(chan input.Action, 8)
			for _, kind := range append([]input.Kind{input.Up, input.OK}, test.keys...) {
				actions <- input.Action{Kind: kind}
			}
			close(actions)
			path := filepath.Join(t.TempDir(), "appearance")
			if err := run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{path: path}, dashboardSources{}, preferences, nil, nil); err != nil {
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
		actions := make(chan input.Action, 4)
		for _, kind := range []input.Kind{input.Up, input.OK, input.Down, input.OK} {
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
		input.Up, input.OK, input.Up,
		input.Right, input.Right, input.Right, input.Right, input.Right,
		input.OK, input.Down, input.OK, input.Down, input.Left, input.Back,
	} {
		actions <- input.Action{Kind: kind}
	}
	close(actions)
	screen := imagedisplay.New()
	now := func() time.Time { return time.Unix(0, 0) }
	if err := run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{}, dashboardSources{}, settingsPages(sections, Options{}), defaults, nil); err != nil {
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
