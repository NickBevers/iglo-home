package app

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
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
