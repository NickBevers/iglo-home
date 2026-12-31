// Command iglo-home is the TV app of Iglo-OS.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"image"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/NickBevers/iglo-home/internal/app"
	"github.com/NickBevers/iglo-home/internal/config"
	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/drm"
	"github.com/NickBevers/iglo-home/internal/display/oledcare"
	"github.com/NickBevers/iglo-home/internal/display/web"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/iglovideo"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/jellyfin"
	"github.com/NickBevers/iglo-home/internal/lgtv"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/ui/playback/loading"
	"github.com/NickBevers/iglo-home/internal/video"
)

func main() {
	backend := flag.String("display", "web", "display backend (drm or web)")
	listen := flag.String("listen", "127.0.0.1:8080", "loopback address for the web display")
	configFile := flag.String("config", "", "path to the settings file")
	playSource := flag.String("play", "", "file or URL to play with the development shortcut")
	flag.Parse()
	cfg, err := config.Load(*configFile)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch *backend {
	case "web":
		err = runWeb(ctx, *listen, cfg, *playSource)
	case "drm":
		err = runTV(ctx, cfg, *playSource)
	default:
		err = fmt.Errorf("unknown display %q. Use drm or web", *backend)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func runWeb(ctx context.Context, address string, cfg config.Config, source string) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	listener, err := web.Listen(ctx, address)
	if err != nil {
		return err
	}
	defer listener.Close()

	actions := make(chan input.Action, 32)
	screen := web.New(actions)
	server := &http.Server{
		Handler:           screen.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	served := make(chan error, 1)
	go func() {
		served <- server.Serve(listener)
		stop()
	}()
	log.Printf("Web display at http://%s", listener.Addr())
	mode := fmt.Sprintf("Web %d × %d", display.Width, display.Height)
	idle := oledcare.New(screen)
	output := idle.Output()
	options, setupErr := appOptions(output, cfg, source, mode, false)
	options.IdleDisplay = idle
	var appErr error
	if setupErr == nil {
		appErr = runApp(ctx, output, actions, options, cfg)
	} else {
		appErr = setupErr
	}

	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		_ = server.Close()
	}
	serveErr := <-served
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(appErr, shutdownErr, serveErr)
}

func runTV(ctx context.Context, cfg config.Config, source string) (result error) {
	screen, err := drm.Open(cfg.DRM.Device, cfg.DRM.Connector)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, screen.Close()) }()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	actions := make(chan input.Action, 32)
	inputErrors := make(chan error, 1)
	go func() {
		err := input.RunLinux(ctx, input.LinuxConfig{
			EvdevPaths:   cfg.Input.EvdevPaths,
			CECDevice:    cfg.Input.CECDevice,
			DisableEvdev: cfg.Input.DisableEvdev,
			DisableCEC:   cfg.Input.DisableCEC,
			OnError:      func(err error) { log.Printf("Input: %v", err) },
		}, actions)
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		inputErrors <- err
		if err != nil {
			stop()
		}
	}()
	idle := oledcare.New(screen)
	output := idle.Output()
	options, err := appOptions(output, cfg, source, screen.Mode(), true)
	if err == nil {
		options.IdleDisplay = idle
		err = runApp(ctx, output, actions, options, cfg)
	}
	stop()
	return errors.Join(err, <-inputErrors)
}

func appOptions(screen display.Display, cfg config.Config, source, mode string, tv bool) (app.Options, error) {
	options := app.Options{Version: version(), Mode: mode, TV: tv}
	stateDir := cfg.StateDir
	if stateDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return options, err
		}
		stateDir = filepath.Join(base, "iglo-home")
	}
	options.AppearancePath = filepath.Join(stateDir, "animated-background")
	options.GameAutosavePath = filepath.Join(stateDir, "game-autosave")
	options.IdlePath = filepath.Join(stateDir, "idle-dimming")
	options.PlaybackDefaultsPath = filepath.Join(stateDir, "playback-defaults.json")
	if tv && cfg.TVBrightness != (config.TVBrightness{}) {
		key, err := config.ReadSecret(cfg.TVBrightness.KeyFile)
		if err != nil {
			return options, fmt.Errorf("LG brightness key: %w", err)
		}
		brightness, err := lgtv.NewBrightness(cfg.TVBrightness.IP, key)
		if err != nil {
			return options, err
		}
		options.SetTVBrightness = brightness.Set
		options.TVBrightnessPath = filepath.Join(stateDir, "tv-brightness")
	}
	player := &mpv.Player{
		Display: screen, DRM: tv, Binary: cfg.MPV.Binary,
		DRMDevice: cfg.DRM.Device, DRMConnector: cfg.DRM.Connector, DRMMode: cfg.MPV.DRMMode,
		SDRVideoOverlay: cfg.MPV.SDRVideoOverlay, DisableHDR10Scanout: cfg.MPV.DisableHDR10Scanout, HDRRenderSize: cfg.MPV.HDRRenderSize,
		HWDec: cfg.MPV.HWDec, AudioDevice: cfg.MPV.AudioDevice, DRMFormat: cfg.MPV.DRMFormat, AudioSPDIF: cfg.MPV.AudioSPDIF,
		AudioStreamSilence: cfg.MPV.AudioStreamSilence,
	}
	films, err := filmsOptions(cfg, stateDir, options.Version)
	if err != nil {
		return options, err
	}
	if films.Provider != nil {
		films.Player = player
		options.Films = films
	}
	if cfg.Music.URL != "" {
		token, err := config.ReadSecret(cfg.Music.TokenFile)
		if err != nil {
			return options, fmt.Errorf("music: %w", err)
		}
		client, err := music.NewWithCA(cfg.Music.URL, token, cfg.Music.CAFile)
		if err != nil {
			return options, err
		}
		options.Music = client
		if tv && cfg.Music.BackdropVideo != "" {
			source, err := filepath.Abs(cfg.Music.BackdropVideo)
			if err != nil {
				return options, fmt.Errorf("music backdrop: %w", err)
			}
			options.PlayMusicVideo = func(ctx context.Context, frame *image.RGBA, updates <-chan mpv.MusicBackdropState) error {
				return player.MusicBackdrop(ctx, source, frame, updates)
			}
		}
	}
	if cfg.Games.URL != "" || cfg.Games.TokenFile != "" || cfg.Games.CAFile != "" {
		token, err := config.ReadSecret(cfg.Games.TokenFile)
		if err != nil {
			return options, fmt.Errorf("games: %w", err)
		}
		options.GameCatalog, err = games.NewCatalog(cfg.Games.URL, token, cfg.Games.CAFile)
		if err != nil {
			return options, err
		}
	}
	if cfg.Games.Host != "" || cfg.Games.DirectHost != "" {
		client, err := games.New(games.Options{
			Host: cfg.Games.Host, DirectHost: cfg.Games.DirectHost,
			Executable: cfg.Games.Moonlight, DRM: tv,
			Handoff: func(run func() error) error { return display.WithRelease(screen, run) },
			StreamHandoff: func(title string, artwork image.Image, run func() error) error {
				output, ok := screen.(display.LoadingDisplay)
				if !ok {
					return display.WithRelease(screen, run)
				}
				frame, _, err := loading.New(loading.Details{
					Title: title, Artwork: artwork, Status: "Starting game stream…", HideControls: true,
				}, time.Now())
				if err != nil {
					return err
				}
				return display.WithLoadingFrame(output, frame, display.SDR, run)
			},
		})
		if err != nil {
			return options, err
		}
		if !client.HasWolfApps() && options.GameCatalog == nil {
			return options, errors.New("games.direct_host needs a games catalog")
		}
		options.Games = client
	}
	if source == "" {
		return options, nil
	}
	options.Play = func(ctx context.Context, actions <-chan input.Action) error {
		err := player.Play(ctx, mpv.LocalRequest(ctx, source), actions, nil)
		if err != nil && ctx.Err() == nil {
			log.Printf("Playback: %v", err)
		}
		return err
	}
	return options, nil
}

func filmsOptions(cfg config.Config, stateDir, version string) (app.FilmsOptions, error) {
	var films app.FilmsOptions
	if cfg.VideoProvider == "iglo-video" {
		settings := cfg.IgloVideo
		client, err := iglovideo.New(iglovideo.Options{
			Address: settings.Address, ServerName: settings.ServerName,
			RootFile: settings.RootCAFile, RootSHA256: settings.RootSHA256,
			DeviceLabel: settings.DeviceLabel, SessionPath: filepath.Join(stateDir, "iglo-video-session.json"),
		})
		if err != nil {
			return films, fmt.Errorf("iglo_video: %w", err)
		}
		films.LibraryLanguages = libraryLanguages(settings.Libraries)
		films.AudioLanguage, films.SubtitleLanguage = settings.AudioLanguage, settings.SubtitleLanguage
		switch {
		case cfg.InvalidJellyfin:
			log.Print("Jellyfin fallback disabled. Check the Jellyfin settings.")
		case cfg.Jellyfin.Configured():
			fallback, err := jellyfinOptions(cfg.Jellyfin, stateDir, version)
			if err != nil {
				log.Print("Jellyfin fallback disabled. Check the Jellyfin settings.")
			} else if _, err := fallback.Provider.Catalog(context.Background()); err != nil {
				log.Print("Jellyfin fallback disabled. Sign in to Jellyfin again.")
			} else {
				films.Fallback = &fallback
			}
		}
		films.Provider = &iglovideo.Provider{Client: client, JellyfinFallback: films.Fallback != nil}
		return films, nil
	}
	if !cfg.Jellyfin.Configured() {
		return films, nil
	}
	settings, err := jellyfinOptions(cfg.Jellyfin, stateDir, version)
	films.Provider = settings.Provider
	films.LibraryLanguages = settings.LibraryLanguages
	films.AudioLanguage, films.SubtitleLanguage = settings.Languages.Audio, settings.Languages.Subtitles
	return films, err
}

func jellyfinOptions(cfg config.Jellyfin, stateDir, version string) (app.FilmsFallback, error) {
	var settings app.FilmsFallback
	jellyfinURL := cfg.URL
	if jellyfinURL == "" && cfg.Discover {
		// Default app name documented by Iglo-OS on 2026-12-10.
		jellyfinURL = "https://jellyfin.iglo.local"
	}
	host, err := os.Hostname()
	if err != nil {
		return settings, err
	}
	device := fmt.Sprintf("%x", sha256.Sum256([]byte("iglo-home:"+host)))
	client, err := jellyfin.New(jellyfinURL, device, version)
	if err != nil {
		return settings, err
	}
	settings.Provider = &jellyfin.Provider{Client: client, SessionPath: filepath.Join(stateDir, "jellyfin-session.json")}
	settings.LibraryLanguages = libraryLanguages(cfg.Libraries)
	settings.Languages = video.Languages{Audio: cfg.AudioLanguage, Subtitles: cfg.SubtitleLanguage}
	return settings, nil
}

func libraryLanguages(libraries map[string]config.LanguagePreference) map[string]video.Languages {
	languages := make(map[string]video.Languages, len(libraries))
	for name, preference := range libraries {
		languages[strings.ToLower(name)] = video.Languages{Audio: preference.Audio, Subtitles: preference.Subtitles}
	}
	return languages
}

func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "Development build"
	}
	if label := info.Main.Version; label != "" && label != "(devel)" && !strings.HasPrefix(label, "v0.0.0-") {
		return label
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && len(setting.Value) >= 8 {
			return "Development build " + setting.Value[:8]
		}
	}
	return "Development build"
}
