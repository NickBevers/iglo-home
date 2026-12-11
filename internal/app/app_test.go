package app

import (
	"bytes"
	"context"
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
)

var sections = home.Sections(home.Build{Version: "test", Output: "Test", Platform: "linux arm64", Go: "go"})

func TestNavigate(t *testing.T) {
	inSettings := home.View{Section: home.Settings, Group: 2, InPane: true}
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
		{"down moves through groups", inSettings, input.Down, home.View{Section: home.Settings, Group: 3, InPane: true}},
		{"up moves through groups", inSettings, input.Up, home.View{Section: home.Settings, Group: 1, InPane: true}},
		{"groups stop at the end", home.View{Section: home.Settings, Group: 3, InPane: true}, input.Down, home.View{Section: home.Settings, Group: 3, InPane: true}},
		{"back leaves and keeps the group", inSettings, input.Back, home.View{Section: home.Settings, Group: 2}},
		{"left leaves and keeps the group", inSettings, input.Left, home.View{Section: home.Settings, Group: 2}},
		{"back on the rail stays", home.View{Section: home.Games}, input.Back, home.View{Section: home.Games}},
		{"home returns to the start", inSettings, input.Home, home.View{}},
		{"leaving settings forgets the group", home.View{Section: home.Settings, Group: 2}, input.Down, home.View{Section: home.Games}},
		{"play does nothing here", home.View{Section: home.Music}, input.PlayPause, home.View{Section: home.Music}},
	}
	for _, c := range cases {
		if got := navigate(c.from, c.kind, sections, homecards.Content{}); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// The display must end up showing the same frame as a full draw of the view
// that the keys lead to.
func TestRunPresentsEachMove(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC) }
	screen := imagedisplay.New()
	actions := make(chan input.Action, 8)
	for _, kind := range []input.Kind{input.Right, input.Up, input.OK, input.Down, input.Down} {
		actions <- input.Action{Kind: kind}
	}
	close(actions)
	if err := run(context.Background(), screen, actions, sections, now, nil, [home.SectionCount]catalogLoader{}, nil, appearance{}, dashboardSources{}); err != nil {
		t.Fatal(err)
	}

	shell, err := home.New(sections)
	if err != nil {
		t.Fatal(err)
	}
	want := image.NewRGBA(display.Bounds())
	shell.Draw(want, home.View{Section: home.Settings, Group: 2, InPane: true}, now())
	if got := screen.Snapshot(display.Bounds()); !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("the display differs from a full draw of Settings, Input")
	}
}
