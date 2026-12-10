// Package app connects the menu, display and shared input actions.
package app

import (
	"context"
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/home"
)

func Run(ctx context.Context, screen display.Display, actions <-chan input.Action, version, mode string) error {
	menu, err := home.New()
	if err != nil {
		return err
	}
	frame := image.NewRGBA(display.Bounds())
	focus := 0
	panel := false
	redraw := func() error {
		now := time.Now()
		if !panel {
			return screen.Present(frame, menu.Draw(frame, focus, now))
		}
		title := home.TileLabel(focus)
		lines := []string{"Coming in phase 2."}
		if focus == home.Settings {
			lines = []string{"Version  " + version, "Display  " + mode}
		}
		return screen.Present(frame, menu.DrawPanel(frame, title, lines, now))
	}
	if err := redraw(); err != nil {
		return err
	}
	clock := time.NewTimer(untilNextMinute())
	defer clock.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-clock.C:
			if err := screen.Present(frame, menu.DrawTime(frame, time.Now())); err != nil {
				return err
			}
			clock.Reset(untilNextMinute())
		case action, ok := <-actions:
			if !ok {
				return nil
			}
			previous := focus
			wasPanel := panel
			switch action.Kind {
			case input.Up, input.Left:
				if !panel {
					focus = max(0, focus-1)
				}
			case input.Down, input.Right:
				if !panel {
					focus = min(home.TileCount-1, focus+1)
				}
			case input.OK:
				panel = true
			case input.Back, input.Home:
				panel = false
			}
			if panel != wasPanel {
				if err := redraw(); err != nil {
					return err
				}
			} else if focus != previous {
				regions := menu.DrawFocus(frame, previous, focus)
				if err := screen.Present(frame, regions...); err != nil {
					return err
				}
			}
		}
	}
}

func untilNextMinute() time.Duration {
	now := time.Now()
	return now.Truncate(time.Minute).Add(time.Minute).Sub(now)
}
