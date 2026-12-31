package app

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
)

type gamesScreen struct {
	client   *games.Client
	catalog  games.Catalog
	autosave *gameAutosave
	turn     gameTurn
	memory   *gameMemory
	// Tests set these. Zero means the wall clock and two seconds.
	now   func() time.Time
	limit time.Duration

	console string     // its name, when the page before knows it
	visit   *gameVisit // set on the pages of one game
}

var (
	errReturnHome = errors.New("return to home")
	// errToGame is Home during a game. It leads to the page of that game, and
	// from a Wolf app to the list of apps.
	errToGame = errors.New("return to the game")
)

func (g gamesScreen) root(ctx context.Context) (catalogPage, error) {
	apps, err := g.client.Apps(ctx)
	page := catalogPage{title: "Games"}
	if errors.Is(err, games.ErrNotPaired) {
		page.notice = "Start pairing here, then enter the PIN in Iglo-OS Gaming."
		page.entries = []catalogEntry{command("Pair Moonlight", func(ctx context.Context, actions <-chan input.Action) error {
			return tell(withMoonlight(ctx, actions, true, g.client.Pair), pairProblems, pairRefused)
		})}
		return page, nil
	}
	if err != nil {
		return page, tell(err, appProblems, strangeList)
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
			return tell(withMoonlight(ctx, actions, false, func(ctx context.Context) error {
				return g.client.Play(ctx, remote)
			}), appProblems, appProblem(games.ErrStreamStopped))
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
	ending := false
	for {
		select {
		case err := <-finished:
			if !pairing && !ending {
				log.Printf("Games: session ended without local stop, result %s", gameSessionResult(err, session.Err()))
			}
			if home && (err == nil || errors.Is(err, context.Canceled)) {
				if !pairing {
					return errToGame
				}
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
				ending = true
				cancel()
			case !pairing && action.Kind == input.Home && action.Source == input.ControllerMode:
				// Guide presses during a stream must not end the game.
			case action.Kind == input.Home:
				if !pairing && !ending {
					log.Printf("Games: Home requested, input %s", action.Source)
				}
				home, ending = true, true
				cancel()
			case action.Kind == input.Stop || pairing && action.Kind == input.Back:
				if !pairing && !ending {
					log.Printf("Games: Stop requested, input %s", action.Source)
				}
				ending = true
				cancel()
			}
		}
	}
}

func gameSessionResult(err, sessionErr error) string {
	switch {
	case sessionErr != nil:
		return "context ended"
	case err != nil:
		return "failed"
	default:
		return "finished"
	}
}
