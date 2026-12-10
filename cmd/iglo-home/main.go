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
	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/web"
	"github.com/NickBevers/iglo-home/internal/input"
)

func main() {
	backend := flag.String("display", "web", "display backend")
	listen := flag.String("listen", "127.0.0.1:8080", "loopback address for the web display")
	flag.Parse()
	if *backend != "web" {
		log.Fatalf("display %q is unavailable in this build. Use web", *backend)
	}
	if err := runWeb(*listen); err != nil {
		log.Fatal(err)
	}
}

func runWeb(address string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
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
	appErr := app.Run(ctx, screen, actions, version(), mode)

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
