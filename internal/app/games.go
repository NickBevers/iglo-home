package app

import (
	"context"
	"errors"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
)

type gamesScreen struct {
	client  *games.Client
	catalog games.Catalog
	// Tests set these. Zero means the wall clock and two seconds.
	now   func() time.Time
	limit time.Duration
}

var errReturnHome = errors.New("return to home")

func (g gamesScreen) root(ctx context.Context) (catalogPage, error) {
	apps, err := g.client.Apps(ctx)
	page := catalogPage{title: "Games"}
	if errors.Is(err, games.ErrNotPaired) {
		page.notice = "Start pairing here, then enter the PIN in Iglo-OS Gaming."
		page.entries = []catalogEntry{command("Pair Moonlight", func(ctx context.Context, actions <-chan input.Action) error {
			return withMoonlight(ctx, actions, true, g.client.Pair)
		})}
		return page, nil
	}
	if err != nil {
		return page, err
	}
	if len(apps) == 0 {
		page.notice = "Wolf has no apps to stream."
		page.entries = []catalogEntry{{reload: true}}
		page.entries[0].row.Title = "Refresh"
		return page, nil
	}
	page.notice = "Choose an app to stream from Wolf."
	for _, remote := range apps {
		page.entries = append(page.entries, command(remote.Name, func(ctx context.Context, actions <-chan input.Action) error {
			return withMoonlight(ctx, actions, false, func(ctx context.Context) error {
				return g.client.Play(ctx, remote)
			})
		}))
	}
	return page, nil
}

func withMoonlight(ctx context.Context, actions <-chan input.Action, pairing bool, run func(context.Context) error) error {
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- run(session) }()
	home := false
	for {
		select {
		case err := <-finished:
			if home && (err == nil || errors.Is(err, context.Canceled)) {
				return errors.Join(errReturnHome, err)
			}
			if err == context.Canceled && session.Err() != nil {
				return nil
			}
			return err
		case action, ok := <-actions:
			switch {
			case !ok:
				actions = nil
				cancel()
			case action.Kind == input.Home:
				home = true
				cancel()
			case action.Kind == input.Stop || pairing && action.Kind == input.Back:
				cancel()
			}
		}
	}
}
