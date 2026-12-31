package oledcare

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/display"
)

type playbackDisplay interface {
	display.HDRDisplay
	display.ReturnDisplay
	PlaybackMode(float64) (mode, device, connector string)
}

// Output retains the hardware playback interfaces when the backend has them.
func (s *Screen) Output() display.Display {
	if output, ok := s.output.(playbackDisplay); ok {
		return &playbackScreen{Screen: s, output: output}
	}
	return s
}

func (s *Screen) Release() error { return s.release(s.output.Release) }

func (s *Screen) release(release func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := release(); err != nil {
		return err
	}
	s.released = true
	s.step = 0
	s.mark = image.Rectangle{}
	s.last = nil
	s.dark = nil
	s.notify()
	return nil
}

func (s *Screen) Acquire() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.output.Acquire(); err != nil {
		return err
	}
	s.released = false
	return nil
}

type playbackScreen struct {
	*Screen
	output playbackDisplay
}

func (s *playbackScreen) PlaybackMode(fps float64) (string, string, string) {
	return s.output.PlaybackMode(fps)
}

func (s *playbackScreen) ReleaseWithFrame(frame *image.RGBA) error {
	return s.release(func() error { return s.output.ReleaseWithFrame(frame) })
}

func (s *playbackScreen) ReleaseHDRFrame(frame *image.RGBA, signal display.HDRSignal) error {
	return s.release(func() error { return s.output.ReleaseHDRFrame(frame, signal) })
}

func (s *playbackScreen) UpdateReleasedFrame(frame *image.RGBA) {
	s.output.UpdateReleasedFrame(frame)
}

func (s *playbackScreen) PresentHidden(frame *image.RGBA, regions ...image.Rectangle) {
	s.output.PresentHidden(frame, regions...)
}
