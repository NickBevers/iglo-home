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
	"github.com/NickBevers/iglo-home/internal/ui/home"
)

type Options struct {
	Version string
	Mode    string
	TV      bool
	Play    func(context.Context, <-chan input.Action) error
	Films   FilmsOptions
	Music   *music.Client
	Games   *games.Client
	Phone   string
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
		media[home.Music] = (musicScreen{options.Music}).root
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
	return run(ctx, screen, actions, sections, time.Now, options.Play, media, control)
}

func run(ctx context.Context, screen display.Display, actions <-chan input.Action, sections []home.Section, now func() time.Time, play func(context.Context, <-chan input.Action) error, media [home.SectionCount]catalogLoader, control func(context.Context, input.Kind) error) error {
	shell, err := home.New(sections)
	if err != nil {
		return err
	}
	frame := image.NewRGBA(display.Bounds())
	var view home.View
	if err := screen.Present(frame, shell.Draw(frame, view, now())); err != nil {
		return err
	}
	clock := time.NewTimer(untilNextMinute(now()))
	defer clock.Stop()
	var notice bool

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-clock.C:
			if err := screen.Present(frame, shell.DrawTime(frame, now())); err != nil {
				return err
			}
			clock.Reset(untilNextMinute(now()))
		case action, ok := <-actions:
			if !ok {
				return nil
			}
			if control != nil && mediaKey(action.Kind) {
				if err := control(ctx, action.Kind); err != nil {
					shell.Draw(frame, view, now())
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
				shell.Draw(frame, view, now())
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
			if open := media[view.Section]; open != nil && (action.Kind == input.OK || action.Kind == input.Right) {
				toHome, err := (catalogContext{screen, frame, actions, control}).run(ctx, sections[view.Section].Label, open)
				if err != nil {
					return err
				}
				if toHome {
					view = home.View{}
				}
				notice = false
				shell.Draw(frame, view, now())
				if err := screen.Present(frame); err != nil {
					return err
				}
				clock.Reset(untilNextMinute(now()))
				continue
			}
			next := navigate(view, action.Kind, sections)
			if notice {
				notice = false
				view = next
				if err := screen.Present(frame, shell.Draw(frame, view, now())); err != nil {
					return err
				}
				continue
			}
			if next == view {
				continue
			}
			damage := shell.Update(frame, view, next)
			view = next
			if err := screen.Present(frame, damage...); err != nil {
				return err
			}
		}
	}
}

// navigate moves the focus. Up and Down move within the rail or the open
// section. Right and OK enter a section that has something to choose; Left
// and Back leave it. Home returns to the start from anywhere.
func navigate(view home.View, kind input.Kind, sections []home.Section) home.View {
	switch kind {
	case input.Home:
		return home.View{}
	case input.Up, input.Down:
		step := 1
		if kind == input.Up {
			step = -1
		}
		if view.InPane {
			view.Group = clamp(view.Group+step, len(sections[view.Section].Groups))
		} else if next := clamp(view.Section+step, len(sections)); next != view.Section {
			view = home.View{Section: next}
		}
	case input.Right, input.OK:
		if sections[view.Section].Enterable() {
			view.InPane = true
		}
	case input.Left, input.Back:
		view.InPane = false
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
