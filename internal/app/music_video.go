package app

import (
	"context"
	"errors"
	"image"
	"time"

	"github.com/NickBevers/iglo-music/api"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer/videocontrols"
)

type musicVideoPlayer func(context.Context, *image.RGBA, <-chan string) error

type musicVideo struct {
	play    musicVideoPlayer
	state   func(context.Context) (api.PlayerState, error)
	control func(context.Context, input.Kind) error
}

func (v musicVideo) run(ctx context.Context, frame *image.RGBA, actions <-chan input.Action, playing bool) (home bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	overlays := make(chan string, 1)
	done := make(chan error, 1)
	go func() { done <- v.play(ctx, frame, overlays) }()
	defer func() {
		cancel()
		if done != nil {
			if playbackErr := <-done; errors.Is(playbackErr, display.ErrRestore) || !errors.Is(playbackErr, context.Canceled) {
				err = errors.Join(err, playbackErr)
			}
		}
	}()

	focus := videocontrols.Toggle
	send := func(overlay string) {
		// Retain the newest overlay while mpv starts or finishes a redraw.
		select {
		case <-overlays:
		default:
		}
		overlays <- overlay
	}
	read := func() (api.PlayerState, error) {
		poll, stop := context.WithTimeout(ctx, theme.MusicVideoRequestTimeout)
		defer stop()
		return v.state(poll)
	}
	timer := time.NewTimer(theme.MusicVideoControlsTime)
	timer.Stop()
	defer timer.Stop()
	var hide <-chan time.Time
	refresh := time.NewTicker(theme.MusicVideoRefresh)
	defer refresh.Stop()
	for {
		select {
		case <-ctx.Done():
			return false, nil
		case err := <-done:
			done = nil
			return false, err
		case <-hide:
			hide = nil
			focus = videocontrols.Toggle
			send("")
		case <-refresh.C:
			state, err := read()
			if err != nil {
				continue
			}
			if state.Track == nil || state.State == api.Stopped {
				return false, nil
			}
			active := state.State == api.Playing || state.State == api.Loading
			if playing != active {
				playing = active
				if hide != nil {
					send(videocontrols.Draw(focus, playing))
				}
			}
		case action, ok := <-actions:
			if !ok {
				return false, nil
			}
			kind := action.Kind
			switch kind {
			case input.Home:
				return true, nil
			case input.Back, input.Menu:
				return false, nil
			case input.Left, input.Right, input.OK, input.PlayPause, input.Previous, input.Next, input.Stop, input.Up, input.Down:
			default:
				continue
			}
			if hide == nil {
				send(videocontrols.Draw(focus, playing))
				timer.Reset(theme.MusicVideoControlsTime)
				hide = timer.C
				continue
			}
			switch kind {
			case input.Left:
				focus = max(videocontrols.Previous, focus-1)
			case input.Right:
				focus = min(videocontrols.VideoOff, focus+1)
			case input.OK:
				if action.Repeat {
					continue
				}
				if focus == videocontrols.VideoOff {
					return false, nil
				}
				kind = [...]input.Kind{input.Previous, input.PlayPause, input.Next}[focus]
			}
			if mediaKey(kind) && !action.Repeat {
				request, stop := context.WithTimeout(ctx, theme.MusicVideoRequestTimeout)
				err := v.control(request, kind)
				stop()
				if err != nil {
					return false, err
				}
				if kind == input.Stop {
					return false, nil
				}
				if kind == input.PlayPause {
					playing = !playing
				}
			}
			send(videocontrols.Draw(focus, playing))
			timer.Reset(theme.MusicVideoControlsTime)
			hide = timer.C
		}
	}
}
