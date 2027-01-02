package app

import (
	"context"
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-home/internal/ui/settings/playbackdefaults"
	"github.com/NickBevers/iglo-home/internal/video"
)

type settingsPane struct {
	screen       *settings.Screen
	pages        settings.Pages
	gameAutosave *gameAutosave
	look         *appearance
	musicVideo   bool
	playback     *playbackDefaults
	idle         *oledcare.Screen
	brightness   *tvBrightness
	now          func() time.Time
	control      func(context.Context, input.Kind) error
	notice       func(string)
	pairPhone    func(context.Context) (bool, error)
}

func (p *settingsPane) run(ctx context.Context, screen display.Display, frame *image.RGBA, actions <-chan input.Action, section int) (bool, error) {
	if p.screen == nil {
		renderer, err := settings.New()
		if err != nil {
			return false, err
		}
		p.screen = renderer
	}
	view := settings.View{Selected: section, Focus: section}
	var header headerControl
	var draft video.TrackDefaults
	categories := video.PlaybackCategories()
	defaults := func() playbackdefaults.Categories {
		page := p.playback.screen()
		if view.PlaybackEditing {
			page[view.ContentRow] = playbackCategory(categories[view.ContentRow], draft)
		}
		return page
	}
	appearance := func() settings.AppearanceOptions {
		return settings.AppearanceOptions{Animated: p.look.animated, Idle: p.look.idle, Deep: p.look.deep, MusicVideo: p.musicVideo}
	}
	draw := func() image.Rectangle {
		shown := view
		shown.HeaderFocused = header == headerHome
		return p.screen.Draw(frame, p.pages, shown, appearance(), defaults(), p.now())
	}
	if err := screen.Present(frame, draw()); err != nil {
		return false, err
	}
	clock := time.NewTimer(untilNextMinute(p.now()))
	defer clock.Stop()
	var brightnessTimer *time.Timer
	var brightnessAt <-chan time.Time
	defer func() {
		if brightnessTimer != nil {
			brightnessTimer.Stop()
		}
	}()
	applyBrightness := func() string {
		if brightnessAt == nil {
			return ""
		}
		brightnessTimer.Stop()
		brightnessAt = nil
		if view.BrightnessLevel == p.brightness.level {
			return ""
		}
		message := p.brightness.apply(ctx, view.BrightnessLevel)
		view.BrightnessLevel = p.brightness.level
		return message
	}
	hasNotice := false
	showNotice := func(message string) error {
		p.notice(message)
		hasNotice = true
		return screen.Present(frame)
	}
	for {
		select {
		case <-ctx.Done():
			return false, nil
		case <-brightnessAt:
			if message := applyBrightness(); message != "" {
				draw()
				if err := showNotice(message); err != nil {
					return false, err
				}
			}
		case <-clock.C:
			damage := p.screen.DrawTime(frame, p.now())
			p.screen.DrawHome(frame, header == headerHome)
			if err := screen.Present(frame, damage); err != nil {
				return false, err
			}
			clock.Reset(untilNextMinute(p.now()))
		case action, ok := <-actions:
			if !ok {
				return false, nil
			}
			if action.Kind == input.HomeHeld {
				continue // only a game waits for it
			}
			if action.Kind == input.Home || header == headerHome && action.Kind == input.OK && !action.Repeat {
				if message := applyBrightness(); message != "" {
					draw()
					if err := showNotice(message); err != nil {
						return false, err
					}
					continue
				}
				return true, nil
			}
			atTop := action.Kind == input.Up &&
				view.Move(input.Up, p.look.idle != nil, p.pages.Actions(view.Selected)) == view
			if next := header.move(action, false, atTop); next != header {
				header = next
				if err := screen.Present(frame, draw()); err != nil {
					return false, err
				}
				continue
			}
			if header != headerNone && headerDirection(action.Kind) {
				continue
			}
			editKey := action.Kind == input.Left || action.Kind == input.Right
			confirmKey := action.Kind == input.OK || action.Kind == input.Back
			if action.Repeat && view.Page == settings.PlaybackDefaults && (confirmKey || view.PlaybackEditing && editKey) {
				continue
			}
			if action.Kind == input.Back && view.Page == settings.Overview {
				return false, nil
			}
			prior := view
			changed, message := p.apply(ctx, view, action)
			if view.PlaybackEditing {
				switch action.Kind {
				case input.Left, input.Right:
					step := 1
					if action.Kind == input.Left {
						step = -1
					}
					if view.PlaybackField == 1 {
						draft.Subtitles = cycleDefault(subtitleDefaults, draft.Subtitles, step)
					} else {
						draft.Audio = cycleDefault(audioDefaults, draft.Audio, step)
					}
					changed = true
				case input.OK:
					if err := p.playback.save(categories[view.ContentRow], draft); err != nil {
						message = "Could not save playback defaults."
					} else {
						view.PlaybackEditing = false
					}
					changed = true
				}
			}
			if view.Page == settings.Brightness {
				switch {
				case editKey:
					view = view.Move(action.Kind, false, nil)
					if view != prior {
						if brightnessTimer == nil {
							brightnessTimer = time.NewTimer(theme.SettingsBrightnessSettle)
						} else {
							brightnessTimer.Reset(theme.SettingsBrightnessSettle)
						}
						brightnessAt = brightnessTimer.C
					}
					changed = true
				case confirmKey:
					if !action.Repeat {
						message = applyBrightness()
						if message == "" {
							view = view.Move(input.Back, false, nil)
						} else {
							draw()
						}
					}
					changed = true
				}
			}
			if !changed {
				view = view.Move(action.Kind, p.look.idle != nil, p.pages.Actions(view.Selected))
				if prior.Page != settings.Brightness && view.Page == settings.Brightness {
					view.BrightnessLevel = p.brightness.level
				}
				if !prior.PlaybackEditing && view.PlaybackEditing {
					draft = p.playback.value(categories[view.ContentRow])
				}
			}
			if view.Page == settings.PairPhone && p.pairPhone != nil {
				toHome, err := p.pairPhone(ctx)
				if err != nil || toHome {
					return toHome, err
				}
				view = prior
				if err := screen.Present(frame, draw()); err != nil {
					return false, err
				}
				clock.Reset(untilNextMinute(p.now()))
				continue
			}
			if message != "" {
				if err := showNotice(message); err != nil {
					return false, err
				}
			} else if hasNotice && (changed || prior != view) {
				hasNotice = false
				if err := screen.Present(frame, draw()); err != nil {
					return false, err
				}
			} else if changed || prior != view {
				damage := p.screen.DrawContent(frame, p.pages, view, appearance(), defaults())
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
	if view.InContent && view.Page == settings.Overview && view.Selected == settings.Games && action.Kind == input.OK && p.gameAutosave != nil {
		targets := p.pages.Actions(view.Selected)
		if view.ContentRow < len(targets) && targets[view.ContentRow] == settings.GameAutosave {
			if !action.Repeat {
				if err := togglePreference(p.gameAutosave.path, &p.gameAutosave.enabled); err != nil {
					return true, "Could not save game autosave setting."
				}
				return true, ""
			}
			return true, ""
		}
	}
	if view.InContent && view.Page == settings.Appearance && action.Kind == input.OK && !action.Repeat {
		var err error
		switch view.ContentRow {
		case settings.IdleDimming:
			err = p.look.adjustIdle()
		case settings.IdleScreen:
			err = togglePreference(p.look.deepPath(), &p.look.deep)
		case settings.AnimatedBackground:
			err = p.look.toggle()
		}
		if err == nil && view.ContentRow != settings.AnimatedBackground && p.idle != nil {
			err = p.idle.SetOLEDSettings(*p.look.idle, p.look.deep)
		}
		if err != nil {
			return true, "Could not save appearance settings."
		}
		return true, ""
	}
	return false, ""
}
