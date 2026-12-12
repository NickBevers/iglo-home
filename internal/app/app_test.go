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
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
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
			if err := run(t.Context(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{path: path}, dashboardSources{}, preferences); err != nil {
				t.Fatal(err)
			}
			want := image.NewRGBA(display.Bounds())
			drawer.Draw(want, preferences, test.view, test.on, now())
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
