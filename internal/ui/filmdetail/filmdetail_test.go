package filmdetail

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

func picture(ink color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(img, img.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
	return img
}

func fade(art image.Image) *image.RGBA {
	return filmpage.Fade(context.Background(), art, filmpage.Veil{From: theme.FilmDetailVeilFrom, End: theme.FilmDetailVeilEnd})
}

func pages() map[string]State {
	both := []Action{{"Resume", Play}, {"From the start", Restart}, {"Next episode", NextEpisode}}
	return map[string]State{
		"film": {Title: "Ember Road", Section: "Films and series", Metadata: []string{"2024", "1 h 54 min"},
			Overview: "Two sisters drive home.", Progress: .6, Left: "43 min left", Actions: both[:2]},
		"episode": {Title: "One Ocean", Section: "Films and series", Breadcrumb: "Blue Planet", Episode: true,
			Metadata: []string{"Season 1", "Episode 2"}, Actions: both, Notice: "Plays through Jellyfin"},
		"long": {Title: strings.Repeat("A very long title ", 20), Section: "Films and series", Breadcrumb: strings.Repeat("Parent", 30),
			Overview: strings.Repeat("A long overview goes on and on. ", 100), Progress: .2, Left: "1 h 2 min left",
			Notice: strings.Repeat("Notice ", 60), Actions: both},
		"bare": {Title: "Bare", Section: "Films and series", Actions: []Action{{"Play", Play}}},
	}
}

func TestFocusMatchesAFullDraw(t *testing.T) {
	art := picture(color.RGBA{200, 90, 40, 255})
	now := time.Date(2027, 1, 1, 20, 42, 0, 0, time.UTC)
	for name, state := range pages() {
		for _, backdrop := range []*image.RGBA{fade(art), nil} {
			canvas, err := filmpage.New(&gamescene.Stills{})
			if err != nil {
				t.Fatal(err)
			}
			screen := New(canvas)
			got, want := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
			screen.Draw(got, state, 0, art, backdrop, now, false)
			before := 0
			for _, focus := range []int{len(state.Actions) - 1, 0} {
				screen.DrawFocus(got, state, before, focus)
				screen.Draw(want, state, focus, art, backdrop, now, false)
				if !slices.Equal(got.Pix, want.Pix) {
					t.Fatalf("%s: focus %d differs from a full draw", name, focus)
				}
				before = focus
			}
		}
	}
}

func TestTextStaysInItsPlace(t *testing.T) {
	canvas, err := filmpage.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	screen := New(canvas)
	for name, state := range pages() {
		l := screen.layout(state)
		if l.notice > theme.FilmPageBottom || len(l.title) > 2 {
			t.Fatalf("%s: notice at %d, %d title lines", name, l.notice, len(l.title))
		}
		if areas := screen.buttons(state, l.buttons); areas[len(areas)-1].Max.X > theme.Right {
			t.Fatalf("%s: buttons end at %v", name, areas[len(areas)-1])
		}
	}
	if l := screen.layout(pages()["long"]); !strings.HasSuffix(l.overview[len(l.overview)-1], "…") {
		t.Fatalf("long overview ends with %q", l.overview[len(l.overview)-1])
	}
}

func TestBackdropFadesIntoInk(t *testing.T) {
	canvas, err := filmpage.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(display.Bounds())
	New(canvas).Draw(frame, pages()["bare"], 0, nil, fade(picture(color.RGBA{200, 90, 40, 255})), time.Now(), true)
	if canvas.Moving() {
		t.Fatal("a backdrop stands still")
	}
	if got := frame.RGBAAt(theme.Width-1, theme.Height-1); got != theme.EventInk {
		t.Fatalf("bottom = %v", got)
	}
	if got := frame.RGBAAt(theme.Width-1, theme.Height/3); got != (color.RGBA{200, 90, 40, 255}) {
		t.Fatalf("right side = %v", got)
	}
	New(canvas).Draw(frame, pages()["bare"], 0, nil, nil, time.Now(), true)
	if !canvas.Moving() {
		t.Fatal("the igloo scene moves")
	}
	New(canvas).Draw(frame, pages()["bare"], 0, nil, nil, time.Now(), false)
	if canvas.Moving() {
		t.Fatal("no frames without animation")
	}
}

func TestMoveStaysOnTheRow(t *testing.T) {
	actions := pages()["episode"].Actions
	for _, c := range []struct {
		from int
		kind input.Kind
		want int
	}{{0, input.Left, 0}, {0, input.Right, 1}, {2, input.Right, 2}, {1, input.Up, 1}, {1, input.Down, 1}} {
		if got := Move(c.from, actions, c.kind); got != c.want {
			t.Fatalf("Move(%d, %v) = %d, want %d", c.from, c.kind, got, c.want)
		}
	}
}

func TestHeaderTakesTheKeysFromThePage(t *testing.T) {
	canvas, err := filmpage.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	screen, state := New(canvas), pages()["film"]
	now := time.Date(2027, 1, 1, 20, 42, 0, 0, time.UTC)
	got, want := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	screen.Draw(got, state, 0, nil, nil, now, false)
	state.Header = filmpage.AtSettings
	screen.DrawFocus(got, state, 0, 0)
	screen.Draw(want, state, 1, nil, nil, now, false) // no button shows the focus
	if !slices.Equal(got.Pix, want.Pix) {
		t.Fatal("a button still shows the focus")
	}
}

func TestPositionWithoutALengthHasNoBar(t *testing.T) {
	canvas, err := filmpage.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	screen, state := New(canvas), pages()["bare"]
	without := screen.layout(state)
	state.Left = "Stopped at 12:05"
	if with := screen.layout(state); with.notice <= without.notice {
		t.Fatal("the position has no place")
	}
}

func TestCancelledFadeGivesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if filmpage.Fade(ctx, picture(color.RGBA{A: 255}), filmpage.Veil{From: 10, End: 20}) != nil {
		t.Fatal("a cancelled fade finished")
	}
}

// A page comes back from the player with other buttons and with artwork that is
// new to it. Only the background may wait: OK already acts on the new buttons.
func TestNewButtonsShowAtOnceWhileTheBackgroundFades(t *testing.T) {
	stills := &gamescene.Stills{}
	screen := func() *Screen {
		canvas, err := filmpage.New(stills)
		if err != nil {
			t.Fatal(err)
		}
		return New(canvas)
	}
	state := pages()["episode"]
	before := state
	before.Actions = before.Actions[:1]
	red, blue := picture(color.RGBA{220, 60, 0, 255}), picture(color.RGBA{0, 90, 220, 255})
	now := time.Unix(1_700_000_000, 0)
	shown, full := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	page := screen()
	page.Draw(shown, before, 0, red, nil, now, true)
	page.Draw(shown, state, 0, blue, nil, now, true)
	if !page.page.Fading() {
		t.Fatal("late artwork does not fade")
	}
	stills.Settle(shown, shown.Rect)
	// Another stills cache, so that this draw leaves the fade alone.
	stills = &gamescene.Stills{}
	screen().Draw(full, state, 0, blue, nil, now, true)
	for _, area := range page.buttons(state, page.layout(state).buttons) {
		for y := area.Min.Y + 20; y < area.Max.Y-20; y++ {
			for x := area.Min.X + 20; x < area.Max.X-20; x++ {
				if shown.RGBAAt(x, y) != full.RGBAAt(x, y) {
					t.Fatalf("a button is not there yet at %d,%d", x, y)
				}
			}
		}
	}
}
