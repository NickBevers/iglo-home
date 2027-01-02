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
	// A host on the home network that answers gives its apps in a few seconds.
	// Moonlight itself would look for 30. This is shorter by choice, because a
	// host that is off should not take that long to report.
	knownTimeout = 10 * time.Second
	// The last request may take 5 seconds. Moonlight saves the pairing after that,
	// and no line says so.
	saveTimeout = 7 * time.Second
	// Nobody types a PIN this fast.
	staleTimeout = 3 * time.Second
)

// PairSteps tell how far a pairing is. They run one after another and must not
// wait, because the time limits wait for them.
type PairSteps struct {
	// Waits runs when the host waits for the PIN, which works until then.
	Waits func(pin string, until time.Time)
	// Over runs when that PIN no longer counts. The host has dealt with it, or its
	// time is up.
	Over func()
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
	switch {
	case errors.Is(err, errPairStale):
		return ErrPairRefused
	case errors.Is(err, errPairSilent):
		// A host that knows this TV already is silent too.
		known, cancel := context.WithTimeout(ctx, c.knownLimit)
		defer cancel()
		if _, err := c.list(known, p.address); err == nil || ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrHostOffline
	}
	return err
}

var (
	errPairStale  = errors.New("an earlier pairing was in the way")
	errPairSilent = errors.New("the host did not ask for a PIN")
)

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
	waits, passed, failed, done := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1), make(chan error, 1)
	log := diagnosis{host: p.address, waits: signal(waits), passed: signal(passed), failed: signal(failed)}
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
	answered := false
	answer := func(limit *time.Timer, rest time.Duration) {
		select {
		case <-waits: // both came at once
			wait(limit)
		default:
		}
		if !answered {
			answered = true
			p.steps.Over()
		}
		limit.Reset(rest)
	}
	limit := time.NewTimer(p.client.seekLimit)
	defer limit.Stop()
	var over error // why this side ended it
	stopped := false
	pass := func() {
		passed = nil
		answer(limit, p.client.saveLimit)
	}
	fail := func() {
		if failed = nil; stopped {
			return // that comes from the end
		}
		select {
		case <-waits:
			wait(limit)
		default:
		}
		if log.refused.Load() && !answered && !began.IsZero() && time.Since(began) < p.client.staleLimit {
			over, stopped = errPairStale, true
			stop()
			return
		}
		answer(limit, p.client.failedLimit)
	}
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
		case <-passed:
			pass()
		case <-failed:
			fail()
		case <-limit.C:
			// What Moonlight has said by now came before the limit.
			select {
			case <-waits:
				wait(limit)
				continue
			case <-passed:
				pass()
				continue
			case <-failed:
				fail()
				continue
			default:
			}
			switch {
			case answered:
			case !began.IsZero():
				over = ErrPINExpired
				p.steps.Over()
			case !log.reads.Load():
				wait(limit) // nobody can tell, so the PIN has to be there
				continue
			default:
				over = errPairSilent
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
