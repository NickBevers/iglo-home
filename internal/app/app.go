// Package app runs the shell: it turns input actions into moves of the focus
// and sends the changed parts of the frame to the display.
package app

import (
	"context"
	"errors"
	"image"
	"runtime"
	"slices"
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
	sources := dashboardSources{music: options.Music}
	if options.Films.Provider != nil {
		sources.films = newFilms(options.Films)
		media[home.Films] = sources.films.root
		enableSection(sections, home.Films, options.Films.Provider.Name(), "Continue watching, browse your libraries or find a film or series.")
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
	return run(ctx, screen, actions, sections, time.Now, options.Play, media, control, look, sources)
}

func run(ctx context.Context, screen display.Display, actions <-chan input.Action, sections []home.Section, now func() time.Time, play func(context.Context, <-chan input.Action) error, media [home.SectionCount]catalogLoader, control func(context.Context, input.Kind) error, look appearance, sources dashboardSources) error {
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
	var content homecards.Content
	if sources.films != nil {
		content.Library = homecards.Loading
		content.Service = sources.films.Provider.Name()
	}
	elapsed := func() time.Duration {
		if look.animated {
			return time.Since(started)
		}
		return 0
	}
	draw := func() image.Rectangle {
		if view.InPane {
			return shell.Draw(frame, view, now())
		}
		return launcher.Draw(frame, content, view.Section, now(), elapsed())
	}
	if look.animated {
		started = time.Now()
	}
	if err := screen.Present(frame, draw()); err != nil {
		return err
	}
	clock := time.NewTimer(untilNextMinute(now()))
	defer clock.Stop()
	motion := time.NewTimer(theme.DashboardPanInterval)
	motion.Stop()
	defer motion.Stop()
	var tick <-chan time.Time
	updateMotion := func() {
		if !view.InPane && look.animated {
			motion.Reset(theme.DashboardPanInterval)
			tick = motion.C
		} else {
			motion.Stop()
			tick = nil
		}
	}
	updateMotion()
	var notice bool
	var filmsData dashboardFilms
	var musicData dashboardMusic
	var filmsReady <-chan dashboardFilms
	var musicReady <-chan dashboardMusic
	var cancelFilms, cancelMusic context.CancelFunc
	stopRefresh := func() {
		if cancelFilms != nil {
			cancelFilms()
		}
		if cancelMusic != nil {
			cancelMusic()
		}
	}
	defer stopRefresh()
	refreshFilms := func() {
		if sources.films != nil && filmsReady == nil {
			previous := filmsData
			filmsReady, cancelFilms = dashboardLoad(ctx, func(ctx context.Context) dashboardFilms {
				return sources.films.dashboard(ctx, previous)
			})
		}
	}
	refreshMusic := func() {
		if sources.music != nil && musicReady == nil {
			previous := musicData
			musicReady, cancelMusic = dashboardLoad(ctx, func(ctx context.Context) dashboardMusic {
				return loadDashboardMusic(ctx, sources.music, previous)
			})
		}
	}
	refreshFilms()
	refreshMusic()
	filmsClock := time.NewTicker(theme.DashboardFilmsRefresh)
	defer filmsClock.Stop()
	musicClock := time.NewTicker(theme.DashboardMusicRefresh)
	defer musicClock.Stop()

	presentDashboardChange := func(update func() []image.Rectangle) error {
		if view.InPane {
			return nil
		}
		if focus := content.ClampFocus(view.Section); focus != view.Section {
			view.Section = focus
			return screen.Present(frame, draw())
		}
		return screen.Present(frame, update()...)
	}
	// A catalog can stay open longer than a pending Dashboard request.
	// Keep its previous art and start a fresh read on return.
	refreshAfterCatalog := func() {
		stopRefresh()
		filmsReady, musicReady = nil, nil
		refreshFilms()
		refreshMusic()
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-filmsClock.C:
			if !view.InPane {
				refreshFilms()
			}
		case <-musicClock.C:
			if !view.InPane {
				refreshMusic()
			}
		case data := <-filmsReady:
			filmsReady = nil
			filmsData = data
			if content.Library == data.library && slices.Equal(content.Resume, data.items) {
				continue
			}
			if index := view.Section - homecards.FirstResume; index >= 0 && index < len(content.Resume) {
				id := content.Resume[index].ID
				resumed := slices.IndexFunc(data.items, func(item homecards.Resume) bool { return item.ID == id })
				if resumed >= 0 {
					view.Section = homecards.FirstResume + resumed
				} else {
					// Keep a refresh from switching the action under OK to another title.
					view.Section = home.Films
				}
			}
			content.Library, content.Resume = data.library, data.items
			if err := presentDashboardChange(func() []image.Rectangle {
				return launcher.DrawFilms(frame, content, view.Section)
			}); err != nil {
				return err
			}
		case data := <-musicReady:
			musicReady = nil
			musicData = data
			if content.Music == data.item {
				continue
			}
			content.Music = data.item
			if err := presentDashboardChange(func() []image.Rectangle {
				return []image.Rectangle{launcher.DrawMusic(frame, content.Music, view.Section)}
			}); err != nil {
				return err
			}
		case <-tick:
			if damage := launcher.DrawHeader(frame, view.Section, now(), elapsed(), false); !damage.Empty() {
				if err := screen.Present(frame, damage); err != nil {
					return err
				}
			}
			updateMotion()
		case <-clock.C:
			var damage image.Rectangle
			if view.InPane {
				damage = shell.DrawTime(frame, now())
			} else {
				damage = launcher.DrawHeader(frame, view.Section, now(), elapsed(), true)
			}
			if err := screen.Present(frame, damage); err != nil {
				return err
			}
			clock.Reset(untilNextMinute(now()))
		case action, ok := <-actions:
			if !ok {
				return nil
			}
			action.Kind = action.Direction()
			if control != nil && mediaKey(action.Kind) {
				if err := control(ctx, action.Kind); err != nil {
					draw()
					shell.DrawNotice(frame, err.Error())
					notice = true
					if err := screen.Present(frame); err != nil {
						return err
					}
				}
				refreshMusic()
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
			section := view.Section
			if !view.InPane && action.Kind == input.OK {
				switch {
				case section == homecards.NowPlaying:
					section = home.Music
				case section >= homecards.FirstResume:
					index := section - homecards.FirstResume
					if index < len(filmsData.play) {
						err := filmsData.play[index](ctx, actions)
						if errors.Is(err, display.ErrRestore) {
							return err
						}
						if ctx.Err() != nil {
							return nil
						}
						draw()
						notice = err != nil
						if notice {
							shell.DrawNotice(frame, "Could not resume this title.")
						}
						if err := screen.Present(frame); err != nil {
							return err
						}
						refreshAfterCatalog()
						clock.Reset(untilNextMinute(now()))
						continue
					}
					if content.Library == homecards.Disconnected {
						refreshFilms()
						continue
					}
					section = home.Films
				}
			}
			if section < home.Settings && media[section] != nil && action.Kind == input.OK {
				toHome, err := (catalogContext{screen, frame, actions, control}).run(ctx, sections[section].Label, media[section])
				if err != nil {
					return err
				}
				if toHome {
					view = home.View{}
				}
				refreshAfterCatalog()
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
			next := navigate(view, action.Kind, sections, content)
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
				damage = launcher.Move(frame, content, view.Section, next.Section, now(), elapsed())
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
func navigate(view home.View, kind input.Kind, sections []home.Section, content homecards.Content) home.View {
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
	if view.Section == home.Settings && kind == input.OK {
		view.InPane = true
		return view
	}
	next := content.Move(view.Section, kind)
	if next != view.Section {
		return home.View{Section: next}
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
