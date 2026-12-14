package app

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/homebutton"
	"github.com/NickBevers/iglo-home/internal/ui/settingsgear"
)

func TestSectionSettingsReturnsToPreviousSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []input.Kind
		want int
	}{
		{"gear", []input.Kind{input.Up, input.OK, input.Back}, 0},
		{"menu", []input.Kind{input.Down, input.Menu}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 8)}
			actions := make(chan input.Action, 8)
			frame := image.NewRGBA(display.Bounds())
			calls := 0
			opened := make(chan int, 1)
			root := func(context.Context) (catalogPage, error) {
				return catalogPage{entries: []catalogEntry{
					command("First", func(context.Context, <-chan input.Action) error { opened <- 0; return nil }),
					command("Second", func(context.Context, <-chan input.Action) error { opened <- 1; return nil }),
				}}, nil
			}
			done := make(chan error, 1)
			go func() {
				c := catalogContext{display: screen, frame: frame, actions: actions, settings: func(context.Context) (bool, error) {
					calls++
					return false, nil
				}}
				_, err := c.run(ctx, "Games", root)
				done <- err
			}()
			screen.waitForPage(t)
			gear := screen.Snapshot(settingsgear.Bounds())
			x, y := gear.Bounds().Min.X, gear.Bounds().Min.Y
			if gear.RGBAAt(x+12, y+12) == gear.RGBAAt(x, y) {
				t.Fatal("expected a visible settings button")
			}
			for _, key := range tc.keys {
				actions <- input.Action{Kind: key}
			}
			actions <- input.Action{Kind: input.OK}
			select {
			case got := <-opened:
				if got != tc.want {
					t.Fatalf("opened entry %d, want %d", got, tc.want)
				}
			case <-ctx.Done():
				t.Fatal("settings did not return to the catalogue")
			}
			close(actions)
			if err := <-done; err != nil || calls != 1 {
				t.Fatalf("settings calls=%d, error=%v", calls, err)
			}
		})
	}
}

func TestHomeHeaderLeavesNestedCatalog(t *testing.T) {
	root := func(context.Context) (catalogPage, error) {
		open := func(context.Context) (catalogPage, error) {
			return catalogPage{title: "Nested"}, nil
		}
		return catalogPage{title: "Root", entries: []catalogEntry{link("Open", "", open)}}, nil
	}
	screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 4)}
	actions := make(chan input.Action, 1)
	done := make(chan bool, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		home, err := (catalogContext{
			display: screen, frame: image.NewRGBA(display.Bounds()), actions: actions,
			settings: func(context.Context) (bool, error) {
				t.Error("Home opened Settings")
				return false, nil
			},
		}).run(ctx, "Films and series", root)
		if err != nil {
			t.Error(err)
		}
		done <- home
	}()
	screen.waitForPage(t)
	actions <- input.Action{Kind: input.OK}
	screen.waitForPage(t)
	actions <- input.Action{Kind: input.Up}
	focused := func(box image.Rectangle) bool {
		at := image.Pt(box.Min.X+box.Dx()/2, box.Min.Y)
		return screen.Snapshot(box).RGBAAt(at.X, at.Y) == theme.Focus
	}
	waitFor(t, "Settings focus", func() bool { return focused(settingsgear.Bounds()) })
	actions <- input.Action{Kind: input.Right}
	waitFor(t, "Home focus", func() bool {
		return focused(homebutton.Bounds()) && !focused(settingsgear.Bounds())
	})
	actions <- input.Action{Kind: input.OK}
	waitFor(t, "return to the dashboard", func() bool { return len(done) > 0 })
	if !<-done {
		t.Fatal("Home must return to the dashboard from a nested page")
	}
}
