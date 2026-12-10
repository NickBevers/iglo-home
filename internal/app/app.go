// Package app runs the shell: it turns input actions into moves of the focus
// and sends the changed parts of the frame to the display.
package app

import (
	"context"
	"errors"
	"image"
	"runtime"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
)

type Options struct {
	Version        string
	Mode           string
	TV             bool
	Play           func(context.Context, <-chan input.Action) error
	Films          FilmsOptions
	Music          *music.Client
	Games          *games.Client
	Phone          string
	AppearancePath string
}

func Run(ctx context.Context, screen display.Display, actions <-chan input.Action, options Options) error {
	sections := home.Sections(home.Build{
		Version:  options.Version,
		Output:   options.Mode,
		Platform: runtime.GOOS + " " + runtime.GOARCH,
		Go:       runtime.Version(),
		TV:       options.TV,
	})
	setSetup(sections, home.Films, "Set jellyfin.url in the settings file to connect to your library.")
	setSetup(sections, home.Music, "Set music.url in the settings file to connect to iglo-music-player.")
	setSetup(sections, home.Games, "Install Moonlight and set games.host in the settings file to connect to Wolf.")
	var media [home.SectionCount]catalogLoader
	if options.Films.Client != nil {
		media[home.Films] = newFilms(options.Films).root
		enableSection(sections, home.Films, "Jellyfin", "Continue watching, browse your libraries or find a film or series.")
	}
	var control func(context.Context, input.Kind) error
	if options.Music != nil {
		media[home.Music] = (musicScreen{options.Music}).nowPlaying
		enableSection(sections, home.Music, "iglo-music-player", "Browse your library, manage the queue and see what is playing.")
		control = func(ctx context.Context, action input.Kind) error { return ControlMusic(ctx, options.Music, action) }
	}
	if options.Games != nil {
		media[home.Games] = (gamesScreen{options.Games}).root
		enableSection(sections, home.Games, "Wolf", "Pair Moonlight and launch games offered by Wolf.")
	}
	if options.Phone != "" {
		group := &sections[home.Settings].Groups[3]
		group.Facts = append(group.Facts, home.Fact{Label: "Phone remote", Value: options.Phone})
	}
	look, err := readAppearance(options.AppearancePath)
	if err != nil {
		return err
	}
	settings := &sections[home.Settings]
	settings.Status = "About this device"
	settings.Groups = append(settings.Groups, look.group())
	return run(ctx, screen, actions, sections, time.Now, options.Play, media, control, look)
}

func run(ctx context.Context, screen display.Display, actions <-chan input.Action, sections []home.Section, now func() time.Time, play func(context.Context, <-chan input.Action) error, media [home.SectionCount]catalogLoader, control func(context.Context, input.Kind) error, look appearance) error {
	shell, err := home.New(sections)
	if err != nil {
		return err
	}
	launcher, err := homecards.New(sections)
	if err != nil {
		return err
	}
	frame := image.NewRGBA(display.Bounds())
	var view home.View
	var started time.Time
	draw := func() image.Rectangle {
		if view.InPane {
			return shell.Draw(frame, view, now())
		}
		elapsed := time.Duration(0)
		if look.animated {
			elapsed = time.Since(started)
		}
		return launcher.Draw(frame, view.Section, now(), elapsed)
	}
	if look.animated {
		started = time.Now()
	}
	if err := screen.Present(frame, draw()); err != nil {
		return err
	}
	clock := time.NewTimer(untilNextMinute(now()))
	defer clock.Stop()
	motion := time.NewTimer(theme.LauncherPanInterval)
	motion.Stop()
	defer motion.Stop()
	var tick <-chan time.Time
	updateMotion := func() {
		if !view.InPane && look.animated {
			motion.Reset(theme.LauncherPanInterval)
			tick = motion.C
		} else {
			motion.Stop()
			tick = nil
		}
	}
	updateMotion()
	var notice bool

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick:
			if damage := launcher.DrawBackground(frame, time.Since(started)); !damage.Empty() {
				if err := screen.Present(frame, damage); err != nil {
					return err
				}
			}
			updateMotion()
		case <-clock.C:
			drawTime := launcher.DrawTime
			if view.InPane {
				drawTime = shell.DrawTime
			}
			if err := screen.Present(frame, drawTime(frame, now())); err != nil {
				return err
			}
			clock.Reset(untilNextMinute(now()))
		case action, ok := <-actions:
			if !ok {
				return nil
			}
			if control != nil && mediaKey(action.Kind) {
				if err := control(ctx, action.Kind); err != nil {
					draw()
					shell.DrawNotice(frame, err.Error())
					notice = true
					if err := screen.Present(frame); err != nil {
						return err
					}
				}
				continue
			}
			if action.Kind == input.Menu && play != nil {
				err := play(ctx, actions)
				if errors.Is(err, display.ErrRestore) {
					return err
				}
				if ctx.Err() != nil {
					return nil
				}
				draw()
				notice = err != nil
				if notice {
					shell.DrawNotice(frame, "Could not play this file. Check the terminal.")
				}
				if err := screen.Present(frame); err != nil {
					return err
				}
				clock.Reset(untilNextMinute(now()))
				continue
			}
			if open := media[view.Section]; open != nil && action.Kind == input.OK {
				toHome, err := (catalogContext{screen, frame, actions, control}).run(ctx, sections[view.Section].Label, open)
				if err != nil {
					return err
				}
				if toHome {
					view = home.View{}
				}
				notice = false
				draw()
				if err := screen.Present(frame); err != nil {
					return err
				}
				clock.Reset(untilNextMinute(now()))
				continue
			}
			if view.InPane && action.Kind == input.OK && sections[view.Section].Groups[view.Group].Label == appearanceLabel {
				if err := look.toggle(); err != nil {
					shell.DrawNotice(frame, "Could not save appearance settings.")
					notice = true
				} else {
					sections[view.Section].Groups[view.Group] = look.group()
					started = time.Now()
					draw()
					notice = false
				}
				if err := screen.Present(frame); err != nil {
					return err
				}
				continue
			}
			next := navigate(view, action.Kind, sections)
			if notice || view.InPane != next.InPane {
				notice = false
				view = next
				updateMotion()
				if err := screen.Present(frame, draw()); err != nil {
					return err
				}
				continue
			}
			if next == view {
				continue
			}
			var damage []image.Rectangle
			if view.InPane {
				damage = shell.Update(frame, view, next)
			} else if view.Section != next.Section {
				damage = launcher.Move(frame, view.Section, next.Section)
			}
			if len(damage) == 0 {
				view = next
				continue
			}
			view = next
			if err := screen.Present(frame, damage...); err != nil {
				return err
			}
		}
	}
}

// navigate moves horizontally across the launcher. Settings sits above Games.
func navigate(view home.View, kind input.Kind, sections []home.Section) home.View {
	if kind == input.Home {
		return home.View{}
	}
	if view.InPane {
		switch kind {
		case input.Up:
			view.Group = clamp(view.Group-1, len(sections[view.Section].Groups))
		case input.Down:
			view.Group = clamp(view.Group+1, len(sections[view.Section].Groups))
		case input.Left, input.Back:
			view.InPane = false
		}
		return view
	}
	if view.Section == home.Settings {
		switch kind {
		case input.Down:
			return home.View{Section: home.Games}
		case input.OK:
			view.InPane = true
		}
		return view
	}
	switch kind {
	case input.Left:
		view.Section = clamp(view.Section-1, home.Settings)
	case input.Right:
		view.Section = clamp(view.Section+1, home.Settings)
	case input.Up:
		return home.View{Section: home.Settings}
	}
	return view
}

func clamp(index, count int) int {
	return max(0, min(count-1, index))
}

func untilNextMinute(now time.Time) time.Duration {
	return now.Truncate(time.Minute).Add(time.Minute).Sub(now)
}

func enableSection(sections []home.Section, index int, status, summary string) {
	section := &sections[index]
	section.Launch, section.Ready = true, true
	section.Status, section.Summary, section.Planned = status, summary, nil
	sections[home.Settings].Groups[3].Facts[index].Value = "Configured"
}

func setSetup(sections []home.Section, index int, summary string) {
	section := &sections[index]
	section.Status, section.Summary, section.Planned = "Setup needed", summary, nil
	sections[home.Settings].Groups[3].Facts[index].Value = "Setup needed"
}
