package app

import (
	"context"
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-home/internal/video"
)

type settingsPane struct {
	screen   *settings.Screen
	pages    settings.Pages
	look     *appearance
	playback *playbackDefaults
	idle     *oledcare.Screen
	now      func() time.Time
	control  func(context.Context, input.Kind) error
	notice   func(string)
}

func (p *settingsPane) run(ctx context.Context, screen display.Display, frame *image.RGBA, actions <-chan input.Action) (bool, error) {
	if p.screen == nil {
		renderer, err := settings.New()
		if err != nil {
			return false, err
		}
		p.screen = renderer
	}
	var view settings.View
	appearance := func() settings.AppearanceOptions {
		return settings.AppearanceOptions{Animated: p.look.animated, Idle: p.look.idle}
	}
	draw := func() image.Rectangle {
		return p.screen.Draw(frame, p.pages, view, appearance(), p.playback.screen(), p.now())
	}
	if err := screen.Present(frame, draw()); err != nil {
		return false, err
	}
	clock := time.NewTimer(untilNextMinute(p.now()))
	defer clock.Stop()
	hasNotice := false
	for {
		select {
		case <-ctx.Done():
			return false, nil
		case <-clock.C:
			if err := screen.Present(frame, p.screen.DrawTime(frame, p.now())); err != nil {
				return false, err
			}
			clock.Reset(untilNextMinute(p.now()))
		case action, ok := <-actions:
			if !ok {
				return false, nil
			}
			if action.Kind == input.Home {
				return true, nil
			}
			if action.Kind == input.Back && !view.PlaybackEditing {
				return false, nil
			}
			changed, message := p.apply(ctx, view, action)
			prior := view
			if !changed {
				view = view.Move(action.Kind, p.look.idle != nil)
			}
			if message != "" {
				p.notice(message)
				hasNotice = true
				if err := screen.Present(frame); err != nil {
					return false, err
				}
			} else if hasNotice && (changed || prior != view) {
				hasNotice = false
				if err := screen.Present(frame, draw()); err != nil {
					return false, err
				}
			} else if changed || prior != view {
				damage := p.screen.DrawContent(frame, p.pages, view, appearance(), p.playback.screen())
				if prior != view {
					damage = damage.Union(p.screen.DrawSidebar(frame, view))
				}
				if err := screen.Present(frame, damage); err != nil {
					return false, err
				}
			}
		}
	}
}

func (p *settingsPane) apply(ctx context.Context, view settings.View, action input.Action) (bool, string) {
	if p.control != nil && mediaKey(action.Kind) {
		if err := p.control(ctx, action.Kind); err != nil {
			return true, err.Error()
		}
		return false, ""
	}
	if view.PlaybackEditing && (action.Kind == input.Left || action.Kind == input.Right || action.Kind == input.OK) {
		if action.Repeat {
			return false, ""
		}
		step := 1
		if action.Kind == input.Left {
			step = -1
		}
		category := video.PlaybackCategories()[view.ContentRow]
		if err := p.playback.change(category, view.PlaybackField == 1, step); err != nil {
			return true, "Could not save playback defaults."
		}
		return true, ""
	}
	if view.InContent && view.Selected == settings.Appearance && action.Kind == input.OK {
		var err error
		if view.ContentRow == settings.IdleDimming {
			err = p.look.adjustIdle()
			if err == nil && p.idle != nil {
				err = p.idle.SetLevel(*p.look.idle)
			}
		} else {
			err = p.look.toggle()
		}
		if err != nil {
			return true, "Could not save appearance settings."
		}
		return true, ""
	}
	return false, ""
}
