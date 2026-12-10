// Command iglo-home is the TV app of Iglo-OS.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/NickBevers/iglo-home/internal/app"
	"github.com/NickBevers/iglo-home/internal/config"
	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/drm"
	"github.com/NickBevers/iglo-home/internal/display/web"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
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
	appErr := app.Run(ctx, screen, actions, appOptions(screen, cfg, source, mode, false))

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
	err = app.Run(ctx, screen, actions, appOptions(screen, cfg, source, screen.Mode(), true))
	stop()
	return errors.Join(err, <-inputErrors)
}

func appOptions(screen display.Display, cfg config.Config, source, mode string, tv bool) app.Options {
	options := app.Options{Version: version(), Mode: mode, TV: tv}
	if source == "" {
		return options
	}
	player := &mpv.Player{
		Display: screen, DRM: tv, Binary: cfg.MPV.Binary,
		DRMDevice: cfg.DRM.Device, DRMConnector: cfg.DRM.Connector, DRMMode: cfg.MPV.DRMMode,
		HWDec: cfg.MPV.HWDec, AudioDevice: cfg.MPV.AudioDevice,
	}
	options.Play = func(ctx context.Context, actions <-chan input.Action) error {
		err := player.Play(ctx, mpv.Request{Source: source}, actions, nil)
		if err != nil && ctx.Err() == nil {
			log.Printf("Playback: %v", err)
		}
		return err
	}
	return options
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
