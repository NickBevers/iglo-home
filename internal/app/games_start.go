package app

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
)

// gameStart is a card or a row that plays a game.
type gameStart struct {
	g       gamesScreen
	app     *games.App // a Wolf app, which needs no reservation
	game    games.Game
	options func() games.LaunchOptions // read when it starts
}

const (
	startCancelled = "Cancelled. The game did not start."
	// release asks the service to close the game, but the same network may be down.
	// Then it stays open without a limit. This just fits on its line.
	streamLost = "The connection was lost. Your game may still be open."
)

type prepared struct {
	launch games.Launch
	err    error
}

// reservation is a session on its way. It runs beside the page.
type reservation struct {
	g      gamesScreen
	ctx    context.Context
	done   chan prepared
	turned chan struct{}      // closes when the game before it has gone
	stop   context.CancelFunc // of the wait for that
}

func (s *gameStart) reserve(ctx context.Context) *reservation {
	r := &reservation{g: s.g, ctx: ctx, done: make(chan prepared, 1), turned: make(chan struct{})}
	waiting, stop := context.WithCancel(ctx)
	r.stop = stop
	if s.g.client == nil {
		r.done <- prepared{err: errNoStreamHost}
		return r
	}
	if s.app != nil {
		go func() {
			err := s.g.turn.take(waiting)
			if err == nil {
				close(r.turned)
			}
			r.done <- prepared{err: err}
		}()
		return r
	}
	options := s.options()
	// A cancelled request can still reserve the session, and its ID would be
	// lost. So the request outlives the page, and only the wait for it ends.
	go func() {
		if err := s.g.turn.take(waiting); err != nil {
			r.done <- prepared{err: err}
			return
		}
		close(r.turned)
		request, cancel := context.WithTimeout(context.WithoutCancel(ctx), prepareLimit)
		defer cancel()
		launch, err := s.g.catalog.Prepare(request, s.game.ID, rand.Text(), options)
		if err != nil {
			s.g.turn.leave()
		}
		r.done <- prepared{launch, err}
	}()
	return r
}

// abandon gives up a session, also one that is still to come.
func (r *reservation) abandon() {
	r.stop()
	go func() {
		switch reply := <-r.done; {
		case reply.err != nil:
		case reply.launch.ID == "": // a Wolf app reserves nothing
			r.g.turn.leave()
		default:
			r.g.release(r.ctx, reply.launch.ID)
		}
	}()
}

// play gives Moonlight the screen until the game ends. The service releases
// unused requests and leaves claimed sessions alone. The page must not wait for
// that. The next start does.
func (s *gameStart) play(ctx context.Context, actions <-chan input.Action, launch games.Launch, picture display.Picture) error {
	if s.app != nil {
		defer s.g.turn.leave()
		return withMoonlight(ctx, actions, func(session context.Context, covered func()) error {
			picture.Covered = covered
			return s.g.client.Play(session, *s.app, picture)
		})
	}
	defer func() { go s.g.release(ctx, launch.ID) }()
	return withMoonlight(ctx, actions, func(session context.Context, covered func()) error {
		picture.Covered = covered
		return s.g.client.PlayGame(session, games.App{Name: launch.App}, picture)
	})
}

// tell puts the end of this start in words.
func (s *gameStart) tell(err error) error {
	if s.app != nil {
		return tell(err, appProblems, appProblem(games.ErrStreamStopped))
	}
	return tell(err, startProblems, strangeAnswer)
}

// endsStart says that a key gives up a game before Moonlight has the screen.
func endsStart(action input.Action) bool {
	// The controller mode button does not end a game, also before it starts.
	if action.Kind == input.Home {
		return action.Source != input.ControllerMode
	}
	return action.Kind == input.Back || action.Kind == input.Stop
}

// cancelled takes the keys that wait, and gives the one that ends a start.
func cancelled(actions <-chan input.Action) (input.Action, bool) {
	for len(actions) > 0 {
		if action := <-actions; endsStart(action) {
			return action, true
		}
	}
	return input.Action{}, false
}

// starting is the game that the page on screen starts. Nil is none.
type starting struct {
	*gameStart
	*reservation
	began time.Time
	timer *time.Timer
	words gamepage.Start
	step  int
}

func begin(ctx context.Context, start *gameStart, animated bool) *starting {
	s := &starting{gameStart: start, reservation: start.reserve(ctx), began: time.Now(), words: gamepage.Pressed}
	if !animated {
		s.step = theme.GameStartSteps
	}
	s.timer = time.NewTimer(s.next(0))
	return s
}

// next is how long the page now stays as it is.
func (s *starting) next(passed time.Duration) time.Duration {
	switch {
	case s.step < theme.GameStartSteps:
		return max(0, time.Duration(s.step+1)*theme.GameStartStep-passed)
	case passed < theme.GameStartWait:
		return theme.GameStartWait - passed
	case passed < theme.GameStartSlow:
		return theme.GameStartSlow - passed
	}
	return prepareLimit
}

// advance gives the page the step and the words for this moment.
func (s *starting) advance() {
	passed := time.Since(s.began)
	if s.step < theme.GameStartSteps {
		s.step = min(theme.GameStartSteps, max(s.step, int(passed/theme.GameStartStep)))
	}
	if s.app != nil {
		// The page of the apps only changes when there is something to wait for.
		if s.words = gamepage.Pressed; passed >= theme.GameStartWait && s.turned != nil {
			s.words = gamepage.Closing
		}
	} else if passed >= theme.GameStartWait {
		switch {
		case s.turned != nil:
			s.words = gamepage.Closing
		case passed >= theme.GameStartSlow:
			s.words = gamepage.Slow
		default:
			s.words = gamepage.Preparing
		}
	}
	s.timer.Reset(s.next(passed))
}

func (s *starting) tick() <-chan time.Time {
	if s == nil {
		return nil
	}
	return s.timer.C
}

func (s *starting) turn() <-chan struct{} {
	if s == nil {
		return nil
	}
	return s.turned
}

func (s *starting) reply() <-chan prepared {
	if s == nil {
		return nil
	}
	return s.done
}

// giveUp ends a start that nobody waits for any more.
func (s *starting) giveUp() {
	if s != nil {
		s.timer.Stop()
		s.abandon()
	}
}
