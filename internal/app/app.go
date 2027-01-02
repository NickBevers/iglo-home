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
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/homecards"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-home/internal/ui/setupcard"
)

type Options struct {
	Version              string
	Mode                 string
	TV                   bool
	Play                 func(context.Context, <-chan input.Action) error
	Films                FilmsOptions
	Music                *music.Client
	PlayMusicVideo       musicVideoPlayer
	Games                *games.Client
	GameCatalog          games.Catalog
	GameAutosavePath     string
	Phone                string
	AppearancePath       string
	PlaybackDefaultsPath string
	IdlePath             string
	IdleDisplay          *oledcare.Screen
	SetTVBrightness      func(context.Context, int) error
	TVBrightnessPath     string
}

func Run(ctx context.Context, screen display.Display, actions <-chan input.Action, options Options) error {
	sections := home.Sections(home.Build{
		Version:  options.Version,
		Output:   options.Mode,
		Platform: runtime.GOOS + " " + runtime.GOARCH,
		Go:       runtime.Version(),
		TV:       options.TV,
	})
	setSetup(sections, home.Films, "Connect Iglo Video or Jellyfin in your Iglo Home config.")
	setSetup(sections, home.Music, "Set the Iglo Music player address in your Iglo Home config.")
	setSetup(sections, home.Games, "Install Moonlight and set games.host in the settings file to connect to Wolf.")
	var media [home.SectionCount]catalogLoader
	sources := dashboardSources{music: options.Music, musicVideo: options.PlayMusicVideo}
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
		media[home.Music] = (musicScreen{options.Music}).entry
		enableSection(sections, home.Music, "iglo-music-player", "Browse your library, manage the queue and see what is playing.")
		control = func(ctx context.Context, action input.Kind) error { return ControlMusic(ctx, options.Music, action) }
	}
	if options.GameCatalog != nil {
		enabled, err := readToggle(options.GameAutosavePath)
		if err != nil {
			log.Print("Could not read game autosave setting. Using Off.")
		}
		sources.gameAutosave = &gameAutosave{path: options.GameAutosavePath, enabled: enabled}
	}
	screenGames := gamesScreen{client: options.Games, catalog: options.GameCatalog, autosave: sources.gameAutosave, turn: make(gameTurn, 1), memory: &gameMemory{}}
	defer screenGames.settle(quitLimit)
	if options.GameCatalog != nil {
		media[home.Games] = screenGames.consoles
		enableSection(sections, home.Games, "Games", "Choose a console or search for a game.")
	} else if options.Games.HasWolfApps() {
		media[home.Games], sources.gamesOpening = screenGames.wolfApps, screenGames.wolfWaits
		enableSection(sections, home.Games, "Wolf", "Pair this TV and start the apps that Wolf offers.")
	}
	setup := [home.SectionCount]*setupcard.State{
		home.Films: {Icon: brandicon.Films, Title: "Connect a video library", Detail: sections[home.Films].Summary,
			Next: "After configuring a provider, return here to pair or sign in."},
		home.Music: {Icon: brandicon.Music, Title: "Connect Iglo Music", Detail: sections[home.Music].Summary,
			Next: "Once connected, use Settings › Music to pair a phone."},
	}
	if media[home.Games] == nil {
		media[home.Games] = func(context.Context) (catalogPage, error) { return screenGames.notSetUp(), nil }
	}
	for _, index := range []int{home.Films, home.Music} {
		if media[index] == nil {
			section := sections[index]
			media[index] = func(context.Context) (catalogPage, error) {
				return catalogPage{title: section.Label, notice: section.Summary, setup: setup[index]}, nil
			}
		}
	}
	look, err := readAppearance(options.AppearancePath)
	if err != nil {
		return err
	}
	pages := settingsPages(sections, options)
	if sources.gameAutosave != nil {
		addGameAutosave(&pages, sources.gameAutosave)
	}
	brightness := readTVBrightness(options)
	if options.IdleDisplay == nil {
		return run(ctx, screen, actions, sections, time.Now, options.Play, media, control, look, sources, pages, playback, nil, brightness)
	}
	if err := look.loadIdle(options.IdlePath); err != nil {
		return err
	}
	if err := options.IdleDisplay.SetOLEDSettings(*look.idle, look.deep); err != nil {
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
	err = run(ctx, screen, filtered, sections, time.Now, options.Play, media, control, look, sources, pages, playback, options.IdleDisplay, brightness)
	stop()
	return errors.Join(err, <-filterErrors)
}

func run(ctx context.Context, screen display.Display, actions <-chan input.Action, sections []home.Section, now func() time.Time, play func(context.Context, <-chan input.Action) error, media [home.SectionCount]catalogLoader, control func(context.Context, input.Kind) error, look appearance, sources dashboardSources, preferences settings.Pages, playback *playbackDefaults, idle *oledcare.Screen, brightness *tvBrightness) error {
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
	pane := settingsPane{pages: preferences, gameAutosave: sources.gameAutosave, look: &look, musicVideo: sources.musicVideo != nil, playback: playback, idle: idle, brightness: brightness, now: now, control: control,
		notice: func(message string) { shell.DrawNotice(frame, message) }}
	if sources.music != nil {
		pane.pairPhone = func(ctx context.Context) (bool, error) {
			return (musicScreen{sources.music}).runPairing(ctx, screen, frame, actions, now)
		}
	}
	var ambient *musicVideo
	if sources.musicVideo != nil && sources.music != nil {
		ambient = &musicVideo{play: sources.musicVideo, state: sources.music.State, events: sources.music.Events, control: control}
	}
	openSettings := func(ctx context.Context, section int) (bool, error) {
		return pane.run(ctx, screen, frame, actions, section)
	}
	artCache := artwork.New(catalogArtBudget)
	var content homecards.Content
	if sources.films != nil {
		content.Library = homecards.Loading
		content.Service = sources.films.Provider.Name()
	}
	// remember keeps the button that Up leads back to.
	remember := func() {
		if view.Section < homecards.FirstResume {
			content.Button = view.Section
		}
	}
	draw := func() image.Rectangle {
		remember()
		return launcher.Draw(frame, content, view.Section, now(), look.animated)
	}
	if err := screen.Present(frame, draw()); err != nil {
		return err
	}
	clock := time.NewTimer(untilNextMinute(now()))
	defer clock.Stop()
	motion := time.NewTimer(theme.EventFrame)
	motion.Stop()
	defer motion.Stop()
	var tick <-chan time.Time
	updateMotion := func() {
		if look.animated {
			wait := theme.EventFrame
			if idle != nil && !idle.AllowMotion() {
				wait = theme.HomeRestFrame
			}
			motion.Reset(wait)
			tick = motion.C
		} else {
			motion.Stop()
			tick = nil
		}
	}
	updateMotion()
	var notice string // stays under the cards until a key dismisses it
	showNotice := func(message string) {
		notice = message
		shell.DrawNotice(frame, message)
	}
	var filmsData dashboardFilms
	focus := homeFocus{wanted: true}
	goHome := func() {
		view, focus.wanted = homeView(content), true
	}
	var filmsReady <-chan dashboardFilms
	var musicReady <-chan homecards.Music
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
	// An answer from before Home can have the old order.
	refreshAfterHome := func() {
		if filmsReady != nil {
			cancelFilms()
			filmsReady = nil
		}
		refreshFilms()
	}
	refreshMusic := func() {
		if sources.music != nil && musicReady == nil {
			musicReady, cancelMusic = dashboardLoad(ctx, func(ctx context.Context) homecards.Music {
				return loadDashboardMusic(ctx, sources.music)
			})
		}
	}
	refreshFilms()
	refreshMusic()
	filmsClock := time.NewTicker(theme.DashboardFilmsRefresh)
	defer filmsClock.Stop()
	musicClock := time.NewTicker(theme.DashboardMusicRefresh)
	defer musicClock.Stop()

	presentDashboardChange := func() error {
		view.Section = content.ClampFocus(view.Section)
		remember()
		if damage := launcher.Update(frame, content, view.Section); len(damage) > 0 {
			if notice != "" {
				shell.DrawNotice(frame, notice) // it stays over a new draw
			}
			return screen.Present(frame, damage...)
		}
		return nil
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
			refreshFilms()
		case <-musicClock.C:
			refreshMusic()
		case data := <-filmsReady:
			filmsReady = nil
			filmsData = data
			first := focus.arrives(len(data.items), len(actions))
			if !first && content.Library == data.library && slices.Equal(content.Resume, data.items) {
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
			before := titleAt(content, view)
			content.Library, content.Resume = data.library, data.items
			if first {
				view.Section = homecards.FirstResume
			}
			if err := presentDashboardChange(); err != nil {
				return err
			}
			if titleAt(content, view) != before {
				focus.moved = display.ShownAt(screen)
			}
		case data := <-musicReady:
			musicReady = nil
			if content.Music == data {
				continue
			}
			content.Music = data
			if err := presentDashboardChange(); err != nil {
				return err
			}
		case <-tick:
			// A key goes first, and nothing moves while OLED care covers the menu.
			if len(actions) == 0 && (idle == nil || idle.AllowMotion()) {
				if damage := launcher.Advance(frame, now()); len(damage) > 0 {
					if err := screen.Present(frame, damage...); err != nil {
						return err
					}
				}
			}
			updateMotion()
		case <-clock.C:
			if err := screen.Present(frame, launcher.DrawClock(frame, now())); err != nil {
				return err
			}
			clock.Reset(untilNextMinute(now()))
		case action, ok := <-actions:
			if !ok {
				return nil
			}
			if action.Kind == input.HomeHeld {
				continue // only a game waits for it
			}
			focus.wanted = false
			if focus.early(action) {
				continue
			}
			if control != nil && mediaKey(action.Kind) {
				if err := control(ctx, action.Kind); err != nil {
					draw()
					showNotice(err.Error())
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
				notice = ""
				if err != nil {
					showNotice("Could not play this file. Check the terminal.")
				}
				if err := screen.Present(frame); err != nil {
					return err
				}
				clock.Reset(untilNextMinute(now()))
				continue
			}
			section := view.Section
			if action.Kind == input.OK {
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
						if errors.Is(err, errReturnHome) {
							goHome()
							err = nil
						}
						draw()
						notice = ""
						if err != nil {
							showNotice("Could not resume this title.")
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
				loader := media[section]
				if section == home.Music && view.Section == homecards.NowPlaying && sources.music != nil {
					loader = (musicScreen{sources.music}).nowPlaying
				}
				var opening *catalogPage
				if section == home.Games && sources.gamesOpening != nil {
					opening = sources.gamesOpening()
				}
				toHome, err := (catalogContext{display: screen, frame: frame, actions: actions, control: control, artCache: artCache, musicVideo: ambient, opening: opening, musicBackdrop: func() bool {
					return look.animated
				}, allowBackdropMotion: func() bool {
					return idle == nil || idle.AllowMotion()
				}, woken: func() time.Time {
					if idle == nil {
						return time.Time{}
					}
					return idle.Woken()
				}, settings: func(ctx context.Context) (bool, error) {
					sectionPage := map[int]int{home.Films: settings.Films, home.Music: settings.Music, home.Games: settings.Games}
					return openSettings(ctx, sectionPage[section])
				}}).run(ctx, sections[section].Label, loader)
				if err != nil {
					return err
				}
				if toHome {
					goHome()
				}
				refreshAfterCatalog()
				updateMotion()
				notice = ""
				draw()
				if err := screen.Present(frame); err != nil {
					return err
				}
				clock.Reset(untilNextMinute(now()))
				continue
			}
			next := navigate(view, action.Kind, content)
			if action.Kind == input.Home {
				focus.wanted = true
				refreshAfterHome()
			}
			if next.InPane {
				toHome, err := openSettings(ctx, settings.General)
				if err != nil {
					return err
				}
				if toHome {
					goHome()
					refreshAfterHome()
				}
				if ctx.Err() != nil {
					return nil
				}
				notice = ""
				updateMotion()
				clock.Reset(untilNextMinute(now()))
				if err := screen.Present(frame, draw()); err != nil {
					return err
				}
				continue
			}
			if notice != "" {
				notice = ""
				view = next
				if err := screen.Present(frame, draw()); err != nil {
					return err
				}
				continue
			}
			if next == view {
				continue
			}
			view = next
			remember()
			if damage := launcher.Update(frame, content, view.Section); len(damage) > 0 {
				if err := screen.Present(frame, damage...); err != nil {
					return err
				}
			}
		}
	}
}

// homeFocus moves the focus to the first title when an answer brings it: once
// after the start and once after each Home, unless another key comes first.
type homeFocus struct {
	wanted bool
	moved  time.Time // when an answer last changed the title under the focus
}

// arrives says that the focus belongs on the first of these titles. A key that
// still waits was pressed for what has the focus now.
func (f *homeFocus) arrives(titles, waiting int) bool {
	if !f.wanted || titles == 0 || waiting > 0 {
		return false
	}
	f.wanted = false
	return true
}

// early says that an OK is older than the title that it would act on.
func (f *homeFocus) early(action input.Action) bool {
	return action.Kind == input.OK && !action.At.IsZero() && action.At.Before(f.moved)
}

// titleAt is the title that OK resumes, if any.
func titleAt(content homecards.Content, view home.View) string {
	if index := view.Section - homecards.FirstResume; index >= 0 && index < len(content.Resume) {
		return content.Resume[index].ID
	}
	return ""
}

// homeView is where Home leads: the title to continue, or the first button.
func homeView(content homecards.Content) home.View {
	if len(content.Resume) > 0 {
		return home.View{Section: homecards.FirstResume}
	}
	return home.View{}
}

// navigate moves the focus over the buttons and the tiles of the launcher.
func navigate(view home.View, kind input.Kind, content homecards.Content) home.View {
	if kind == input.Home {
		return homeView(content)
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
