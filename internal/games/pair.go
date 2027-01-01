package games

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"
)

const (
	pairTimeout = 3 * time.Minute
	// Moonlight looks for a host for 10 seconds, after its own slow start.
	seekTimeout = 20 * time.Second
	// Moonlight saves a new pairing right after its last request.
	saveTimeout = 3 * time.Second
	// Nobody types a PIN this fast.
	staleTimeout = 3 * time.Second
)

// PairSteps tell how far a pairing is. They run one after another.
type PairSteps struct {
	// Waits runs when the host waits for the PIN, which works until then.
	Waits func(pin string, until time.Time)
	// Answered runs when the host has dealt with a PIN, right or wrong.
	Answered func()
}

// Pair lets Moonlight wait for a PIN that the caller shows. For the Wolf apps
// it is typed in the authenticated Iglo-OS Gaming page. Only Paired tells if it
// worked, also when the PIN has expired.
//
// Checked on 2026-12-31 against app/cli/pair.cpp, app/gui/CliPair.qml and
// app/backend/nvpairingmanager.cpp of Moonlight Qt v6.2.0. Its window waits for
// an OK at the end, whatever the end is, and nobody sees that. So Pair always
// ends Moonlight itself. A host that does not answer leaves no line in the log.
func (c *Client) Pair(ctx context.Context, host Host, steps PairSteps) error {
	if !c.busy.TryLock() {
		return ErrBusy
	}
	defer c.busy.Unlock()

	number, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return err
	}
	p := pairRun{client: c, address: c.address(host), pin: fmt.Sprintf("%04d", number), steps: steps}
	// A PIN that was wrong or late leaves a pairing behind in Wolf. That one makes
	// it refuse the next, and is gone after that. Checked on 2026-12-31 against
	// pair_phase1 in src/moonlight-server/rest/endpoints.hpp of Wolf.
	if err = p.run(ctx); errors.Is(err, errPairStale) {
		err = p.run(ctx)
	}
	if errors.Is(err, errPairStale) {
		return ErrPairRefused
	}
	return err
}

var errPairStale = errors.New("an earlier pairing was in the way")

type pairRun struct {
	client  *Client
	address string
	pin     string // never in an error or a log
	until   time.Time
	steps   PairSteps
}

func (p *pairRun) run(ctx context.Context) error {
	session, stop := context.WithCancel(ctx)
	defer stop()
	waits, answered, done := make(chan struct{}, 1), make(chan struct{}, 1), make(chan error, 1)
	log := diagnosis{host: p.address, waits: signal(waits), answered: signal(answered)}
	go func() {
		done <- p.client.runLogged(session, nil, &log, "pair", "--pin", p.pin, "--", p.address)
	}()

	var began time.Time // the host waits since then
	wait := func(limit *time.Timer) {
		waits = nil
		if began = time.Now(); p.until.IsZero() {
			p.until = began.Add(p.client.pairLimit)
			p.steps.Waits(p.pin, p.until)
		}
		limit.Reset(time.Until(p.until))
	}
	limit := time.NewTimer(p.client.seekLimit)
	defer limit.Stop()
	var over error // why this side ended it
	stopped := false
	for {
		select {
		case err := <-done:
			switch {
			case ctx.Err() != nil:
				return ctx.Err()
			case !stopped:
				return err
			case over != nil:
				return over
			}
			return log.cause
		case <-waits:
			wait(limit)
		case <-answered:
			answered = nil
			select {
			case <-waits: // both came at once
				wait(limit)
			default:
			}
			if log.refused.Load() && !began.IsZero() && time.Since(began) < p.client.staleLimit {
				over, stopped = errPairStale, true
				stop()
				continue
			}
			p.steps.Answered()
			limit.Reset(p.client.saveLimit)
		case <-limit.C:
			switch {
			case answered == nil:
			case !began.IsZero():
				over = ErrPINExpired
			case !log.reads.Load():
				wait(limit) // nobody can tell, so the PIN has to be there
				continue
			default:
				over = ErrHostOffline
			}
			stopped = true
			stop()
		}
	}
}

// signal gives a function that never waits, and sends once.
func signal(to chan struct{}) func() {
	return func() {
		select {
		case to <- struct{}{}:
		default:
		}
	}
}
