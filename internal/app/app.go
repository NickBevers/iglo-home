// Package app runs the shell: it turns input actions into moves of the focus
// and sends the changed parts of the frame to the display.
package app

import (
	"context"
	"errors"
	"image"
	"log"
	"runtime"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-home/internal/video"
)

type Options struct {
	Version              string
	Mode                 string
	TV                   bool
	Play                 func(context.Context, <-chan input.Action) error
	Films                FilmsOptions
	Music                *music.Client
	Games                *games.Client
	Phone                string
	AppearancePath       string
	PlaybackDefaultsPath string
	IdlePath             string
	IdleDisplay          *oledcare.Screen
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
	playback, err := readPlaybackDefaults(options.PlaybackDefaultsPath)
	if err != nil {
		log.Print("Could not read playback defaults. Using category defaults.")
	}
	if options.Films.Provider != nil {
		sources.films = newFilms(options.Films)
		sources.films.playbackDefaults = playback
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
	look, err := readAppearance(options.AppearancePath)
	if err != nil {
		return err
	}
	pages := settingsPages(sections, options)
	if options.IdleDisplay == nil {
		return run(ctx, screen, actions, sections, time.Now, options.Play, media, control, look, sources, pages, playback, nil)
	}
	if err := look.loadIdle(options.IdlePath); err != nil {
		return err
	}
	if err := options.IdleDisplay.SetLevel(*look.idle); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	filtered := make(chan input.Action, 32)
	filterErrors := make(chan error, 1)
	go func() {
		filterErr := options.IdleDisplay.Filter(ctx, actions, filtered)
		if filterErr != nil {
			stop()
		}
		filterErrors <- filterErr
	}()
	err = run(ctx, screen, filtered, sections, time.Now, options.Play, media, control, look, sources, pages, playback, options.IdleDisplay)
	stop()
	return errors.Join(err, <-filterErrors)
}

func run(ctx context.Context, screen display.Display, actions <-chan input.Action, sections []home.Section, now func() time.Time, play func(context.Context, <-chan input.Action) error, media [home.SectionCount]catalogLoader, control func(context.Context, input.Kind) error, look appearance, sources dashboardSources, preferences settings.Pages, playback *playbackDefaults, idle *oledcare.Screen) error {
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
	var settingsScreen *settings.Screen
	var settingsView settings.View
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
	settingsAppearance := func() settings.AppearanceOptions {
		return settings.AppearanceOptions{Animated: look.animated, Idle: look.idle}
	}
	draw := func() image.Rectangle {
		if view.InPane {
			return settingsScreen.Draw(frame, preferences, settingsView, settingsAppearance(), playback.screen(), now())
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
				damage = settingsScreen.DrawTime(frame, now())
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
			if view.InPane && action.Kind != input.Home && (action.Kind != input.Back || settingsView.PlaybackEditing) {
				if settingsView.PlaybackEditing && (action.Kind == input.Left || action.Kind == input.Right || action.Kind == input.OK) {
					if action.Repeat {
						continue
					}
					step := 1
					if action.Kind == input.Left {
						step = -1
					}
					category := video.PlaybackCategories()[settingsView.ContentRow]
					err := playback.change(category, settingsView.PlaybackField == 1, step)
					if err != nil {
						shell.DrawNotice(frame, "Could not save playback defaults.")
						notice = true
						if err := screen.Present(frame); err != nil {
							return err
						}
					} else if notice {
						notice = false
						if err := screen.Present(frame, draw()); err != nil {
							return err
						}
					} else if err := screen.Present(frame, settingsScreen.DrawContent(frame, preferences, settingsView, settingsAppearance(), playback.screen())); err != nil {
						return err
					}
					continue
				}
				if settingsView.InContent && settingsView.Selected == settings.Appearance && action.Kind == input.OK {
					var err error
					if settingsView.ContentRow == settings.IdleDimming {
						err = look.adjustIdle()
						if err == nil {
							err = idle.SetLevel(*look.idle)
						}
					} else {
						err = look.toggle()
						started = time.Now()
					}
					if err != nil {
						shell.DrawNotice(frame, "Could not save appearance settings.")
						notice = true
						if err := screen.Present(frame); err != nil {
							return err
						}
						continue
					}
					if notice {
						notice = false
						if err := screen.Present(frame, draw()); err != nil {
							return err
						}
					} else if err := screen.Present(frame, settingsScreen.DrawContent(frame, preferences, settingsView, settingsAppearance(), playback.screen())); err != nil {
						return err
					}
					continue
				}
				previous := settingsView
				settingsView = previous.Move(action.Kind, look.idle != nil)
				if previous == settingsView {
					continue
				}
				if notice {
					notice = false
					if err := screen.Present(frame, draw()); err != nil {
						return err
					}
					continue
				}
				damage := settingsScreen.DrawTabs(frame, settingsView)
				if previous.Selected != settingsView.Selected || previous.InContent != settingsView.InContent || previous.ContentRow != settingsView.ContentRow || previous.PlaybackEditing != settingsView.PlaybackEditing || previous.PlaybackField != settingsView.PlaybackField {
					damage = damage.Union(settingsScreen.DrawContent(frame, preferences, settingsView, settingsAppearance(), playback.screen()))
				}
				if err := screen.Present(frame, damage); err != nil {
					return err
				}
				continue
			}
			next := navigate(view, action.Kind, content)
			if next.InPane && !view.InPane {
				if settingsScreen == nil {
					settingsScreen, err = settings.New()
					if err != nil {
						return err
					}
				}
				settingsView = settings.View{InContent: true}
			}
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
			if view.Section != next.Section {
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
func navigate(view home.View, kind input.Kind, content homecards.Content) home.View {
	if kind == input.Home {
		return home.View{}
	}
	if view.InPane {
		if kind == input.Back {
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
}

func setSetup(sections []home.Section, index int, summary string) {
	section := &sections[index]
	section.Status, section.Summary, section.Planned = "Setup needed", summary, nil
}
