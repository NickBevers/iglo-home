package app

import (
	"context"
	"errors"
	"log"
	"sync/atomic"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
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

// settle waits at the end of the app for what a start or a list left behind.
func (g gamesScreen) settle(limit time.Duration) {
	ctx, stop := context.WithTimeout(context.Background(), limit)
	defer stop()
	if g.turn.take(ctx) == nil {
		g.turn.leave()
	}
	g.client.Settle(ctx)
}

var (
	errReturnHome = errors.New("return to home")
	// errToGame is Home during a game. It leads to the page of that game, and
	// from a Wolf app to the list of apps.
	errToGame = errors.New("return to the game")
)

func withMoonlight(ctx context.Context, actions <-chan input.Action, run func(session context.Context, covered func()) error) error {
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan error, 1)
	// Back ends Moonlight until there is a picture. After that it can be a key of
	// the game, but not on the TV remote. Some TVs keep Home of that for
	// themselves, so there Back does what Home does.
	var covered atomic.Bool
	go func() { finished <- run(session, func() { covered.Store(true) }) }()
	home := false
	ending := false
	for {
		select {
		case err := <-finished:
			if !ending {
				log.Printf("Games: session ended without local stop, result %s", gameSessionResult(err, session.Err()))
			}
			if errors.Is(err, display.ErrRestore) {
				return err // whatever ended it
			}
			if home && (err == nil || errors.Is(err, context.Canceled)) {
				return errToGame
			}
			if err == context.Canceled && session.Err() != nil {
				return nil
			}
			return err
		case action, ok := <-actions:
			picture := covered.Load() // once, because it can come in between
			switch {
			case !ok:
				actions = nil
				ending = true
				cancel()
			case leavesGame(action), action.Kind == input.Back && action.Source == input.CEC && picture:
				if !ending {
					log.Printf("Games: Home requested, key %s, input %s", action.Kind, action.Source)
				}
				home, ending = true, true
				cancel()
			case action.Kind == input.Stop || action.Kind == input.Back && !picture:
				if !ending {
					log.Printf("Games: Stop requested, input %s", action.Source)
				}
				ending = true
				cancel()
			}
		}
	}
}

// leavesGame is Home during a game or its start. A short press on a controller
// must not end a game, so there the button has to be held.
func leavesGame(action input.Action) bool {
	return action.Kind == input.HomeHeld || action.Kind == input.Home && action.Source != input.ControllerMode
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
