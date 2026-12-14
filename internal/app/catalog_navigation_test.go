package app

import (
	"context"
	"image"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
)

func TestCatalogNavigationBatchesTapsWithoutPassingConfirm(t *testing.T) {
	in := make(chan input.Action, 4)
	for _, kind := range []input.Kind{input.Down, input.Down, input.OK, input.Down} {
		in <- input.Action{Kind: kind}
	}
	n := catalogNavigation{source: in, replay: make(chan input.Action, 1)}
	r := catalogRoute{rows: make([]browser.Row, 20)}
	down := func(focus int) int { return focus + 1 }
	if moved := n.move(&r, input.Action{Kind: input.Down}, down, 0, len(r.rows)); moved != 3 || r.focus != 3 {
		t.Fatalf("moved %d rows, focus %d", moved, r.focus)
	}
	if got := <-n.source; got.Kind != input.OK {
		t.Fatalf("next action = %s, want OK", got.Kind)
	}
	if got := <-in; got.Kind != input.Down {
		t.Fatalf("action after OK = %s, want Down", got.Kind)
	}
}

func TestCatalogHeldArrowStopsBeforeAControl(t *testing.T) {
	n := catalogNavigation{replay: make(chan input.Action, 1)}
	r := catalogRoute{rows: make([]browser.Row, 20), focus: 4}
	up := func(focus int) int { return focus - 1 }
	if moved := n.move(&r, input.Action{Kind: input.Up, Repeat: true, VerticalSteps: 3}, up, 2, len(r.rows)); moved != 2 || r.focus != 2 {
		t.Fatalf("held arrow moved %d rows, focus %d", moved, r.focus)
	}
	if moved := n.move(&r, input.Action{Kind: input.Up}, up, 2, len(r.rows)); moved != 1 || r.focus != 1 {
		t.Fatalf("next press moved %d rows, focus %d", moved, r.focus)
	}
}

type burstDisplay struct {
	display.Display
	actions chan input.Action
	frames  int
}

func (d *burstDisplay) Present(_ *image.RGBA, _ ...image.Rectangle) error {
	d.frames++
	// Queue the whole burst as the first page replaces the loading screen.
	if d.frames == 2 {
		for range 3 {
			d.actions <- input.Action{Kind: input.Down}
		}
		d.actions <- input.Action{Kind: input.OK}
	}
	return nil
}

func TestCatalogQueuedTapsRedrawOnceBeforeOK(t *testing.T) {
	for _, name := range []string{"Songs", "Film categories"} {
		t.Run(name, func(t *testing.T) {
			screen := &burstDisplay{actions: make(chan input.Action, 4)}
			selected := -1
			root := func(context.Context) (catalogPage, error) {
				page := catalogPage{title: name}
				for i := range 12 {
					page.entries = append(page.entries, command("Item", func(context.Context, <-chan input.Action) error {
						selected = i
						return errReturnHome
					}))
				}
				if name == "Songs" {
					return musicPage(page, 1), nil
				}
				page.gallery = &filmgallery.Layout{Navigation: 8, SideRail: true}
				return page, nil
			}
			if err := <-runCatalog(t, screen, root, screen.actions); err != nil {
				t.Fatal(err)
			}
			if got := screen.frames - 2; got != 1 || selected != 3 {
				t.Fatalf("three taps and OK used %d redraws and selected index %d, want one redraw and index 3", got, selected)
			}
		})
	}
}
