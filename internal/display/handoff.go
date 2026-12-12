package display

import (
	"errors"
	"fmt"
	"image"
)

// ErrRestore means the menu could not take the screen back after playback.
var ErrRestore = errors.New("could not restore the display")

// LoadingDisplay can keep a small frame visible after handing off the screen.
// Updating with nil clears the parked frame before the player restores it.
type LoadingDisplay interface {
	Display
	ReleaseWithFrame(*image.RGBA) error
	UpdateReleasedFrame(*image.RGBA)
}

// HDRSignal is the HDMI transfer function for a parked loading frame.
type HDRSignal uint8

const (
	SDR HDRSignal = 0
	PQ  HDRSignal = 2
	HLG HDRSignal = 3
)

// HDRDisplay can signal HDR and BT.2020 during a playback handoff.
type HDRDisplay interface {
	LoadingDisplay
	ReleaseHDRFrame(*image.RGBA, HDRSignal) error
}

// WithRelease gives run exclusive use of the screen and takes it back when
// run returns. run must stop using the screen before it returns.
func WithRelease(screen Display, run func() error) error {
	return withRelease(screen, screen.Release, run)
}

func WithLoadingFrame(screen LoadingDisplay, frame *image.RGBA, signal HDRSignal, run func() error) error {
	release := screen.ReleaseWithFrame
	if signal != SDR {
		output, ok := screen.(HDRDisplay)
		if !ok {
			return errors.New("display does not support HDR scanout")
		}
		release = func(frame *image.RGBA) error { return output.ReleaseHDRFrame(frame, signal) }
	}
	return withRelease(screen, func() error {
		err := release(frame)
		frame = nil
		return err
	}, run)
}

func withRelease(screen Display, release func() error, run func() error) (err error) {
	if err := release(); err != nil {
		return fmt.Errorf("could not release the display: %w", err)
	}
	defer func() {
		if restoreErr := screen.Acquire(); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("%w: %w", ErrRestore, restoreErr))
		}
	}()
	return run()
}
