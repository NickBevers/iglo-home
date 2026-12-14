package app

import (
	"context"
	"image"
	"net/url"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/homebutton"
	"github.com/NickBevers/iglo-home/internal/ui/musicpairing"
	"github.com/NickBevers/iglo-music/api"
)

const pairStatusInterval = 2 * time.Second

type musicPairCode struct {
	view    musicpairing.State
	id      string
	message string
}

func (m musicScreen) pairCode(ctx context.Context) musicPairCode {
	code, err := m.client.PairCode(ctx)
	if err != nil {
		return musicPairCode{message: err.Error()}
	}
	origin, _ := url.Parse(code.Origins[0])
	view, err := musicpairing.Encode(code.URI, origin.Host, code.Fingerprint, code.ExpiresAt)
	if err != nil {
		return musicPairCode{message: err.Error()}
	}
	return musicPairCode{view: view, id: code.Status}
}

func (m musicScreen) runPairing(ctx context.Context, screen display.Display, frame *image.RGBA, actions <-chan input.Action, now func() time.Time) (bool, error) {
	renderer, err := musicpairing.New()
	if err != nil {
		return false, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return false, err
	}
	var header headerControl
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	timer := time.NewTimer(time.Second)
	timer.Stop()
	defer timer.Stop()
	var tick <-chan time.Time
	var code musicPairCode
	var pending <-chan musicPairCode
	var status <-chan api.PairState
	cancelStatus := func() {}
	defer func() { cancelStatus() }()
	stopStatus := func() {
		cancelStatus()
		status = nil
	}
	load := func() {
		stopStatus()
		result := make(chan musicPairCode, 1)
		pending = result
		go func() { result <- m.pairCode(ctx) }()
	}
	reschedule := func(at time.Time, remaining int) {
		timer.Reset(code.view.ExpiresAt.Sub(at) - time.Duration(remaining-1)*time.Second)
		tick = timer.C
	}
	paint := func() error {
		timer.Stop()
		tick = nil
		at := now()
		remaining := code.view.Remaining(at)
		if pending == nil && remaining > 0 {
			reschedule(at, remaining)
		}
		area := renderer.Draw(frame, code.view, code.message, pending != nil, remaining, header == headerNone)
		homebutton.Draw(frame, icons, homebutton.Bounds(), header == headerHome)
		return screen.Present(frame, area)
	}

	load()
	if err := paint(); err != nil {
		return false, err
	}
	for {
		select {
		case <-ctx.Done():
			return false, nil
		case next := <-pending:
			code, pending = next, nil
			if code.id != "" && code.view.Remaining(now()) > 0 {
				watching, stop := context.WithCancel(ctx)
				cancelStatus = stop
				status = m.watchPairStatus(watching, code.id)
			}
			if err := paint(); err != nil {
				return false, err
			}
		case result := <-status:
			stopStatus()
			code = musicPairCode{view: musicpairing.State{Paired: result == api.PairPaired}}
			if err := paint(); err != nil {
				return false, err
			}
		case <-tick:
			at := now()
			remaining := code.view.Remaining(at)
			if remaining == 0 {
				stopStatus()
				code = musicPairCode{}
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if err := screen.Present(frame, renderer.DrawCountdown(frame, remaining)); err != nil {
				return false, err
			}
			reschedule(at, remaining)
		case action, ok := <-actions:
			if !ok || action.Kind == input.Back && header == headerNone {
				return false, nil
			}
			if action.Kind == input.Home || action.Kind == input.OK && !action.Repeat && header == headerHome {
				return true, nil
			}
			if next := header.move(action, false, action.Kind == input.Up); next != header {
				header = next
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if action.Kind != input.OK || action.Repeat || pending != nil {
				continue
			}
			if code.view.Paired {
				return false, nil
			}
			load()
			if err := paint(); err != nil {
				return false, err
			}
		}
	}
}

func (m musicScreen) watchPairStatus(ctx context.Context, id string) <-chan api.PairState {
	result := make(chan api.PairState, 1)
	go func() {
		ticks := time.NewTicker(pairStatusInterval)
		defer ticks.Stop()
		if state := m.pollPairStatus(ctx, id, ticks.C); state != "" {
			result <- state
		}
	}()
	return result
}

// Poll serially so a slow request cannot build a queue of requests.
func (m musicScreen) pollPairStatus(ctx context.Context, id string, ticks <-chan time.Time) api.PairState {
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-ticks:
			request, cancel := context.WithTimeout(ctx, pairStatusInterval)
			state, err := m.client.PairStatus(request, id)
			cancel()
			if err == nil {
				switch state {
				case api.PairPaired, api.PairExpired, api.PairReplaced:
					return state
				}
			}
		}
	}
}
