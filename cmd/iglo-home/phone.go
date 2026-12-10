package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/NickBevers/iglo-home/internal/app"
	"github.com/NickBevers/iglo-home/internal/config"
	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/phone"
	"github.com/NickBevers/iglo-music/api"
)

func runApp(ctx context.Context, screen display.Display, actions chan input.Action, options app.Options, cfg config.Config) error {
	if cfg.Phone.Listen == "" {
		return app.Run(ctx, screen, actions, options)
	}
	key, err := config.ReadSecret(cfg.Phone.AccessKeyFile)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Phone.Listen)
	if err != nil {
		return err
	}
	defer listener.Close()

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	remote := phone.Config{Actions: actions, AccessKey: key}
	if player := options.Music; player != nil {
		remote.MusicURL = cfg.Music.URL
		remote.MusicState = func(ctx context.Context) (phone.MusicState, error) {
			state, err := player.State(ctx)
			if err != nil {
				return phone.MusicState{}, err
			}
			value := phone.MusicState{State: string(state.State), Position: state.Position, Index: state.Index}
			if state.Track != nil {
				current := phoneTrack(*state.Track)
				value.Track = &current
			}
			value.Queue = make([]phone.Track, len(state.Queue))
			for i, track := range state.Queue {
				value.Queue[i] = phoneTrack(track)
			}
			return value, nil
		}
		remote.MusicAction = func(ctx context.Context, action input.Kind) error {
			return app.ControlMusic(ctx, player, action)
		}
	}
	server := &http.Server{
		Handler:           phone.New(remote),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      8 * time.Second,
		IdleTimeout:       30 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	served := make(chan error, 1)
	go func() {
		served <- server.Serve(listener)
		stop()
	}()
	log.Printf("Phone remote at http://%s", listener.Addr())
	options.Phone = listener.Addr().String()
	appErr := app.Run(ctx, screen, actions, options)
	stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	shutdownErr := server.Shutdown(shutdown)
	if shutdownErr != nil {
		_ = server.Close()
	}
	serveErr := <-served
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(appErr, shutdownErr, serveErr)
}

func phoneTrack(track api.Track) phone.Track {
	return phone.Track{Title: track.Title, Artist: track.Artist, Album: track.Album, Duration: track.Duration}
}
