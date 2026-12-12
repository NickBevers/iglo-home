// Package oledcare dims the Iglo Home interface after inactivity.
package oledcare

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

type Level uint8

const (
	Off Level = iota
	Light
	Medium
	Strong
)

var labels = [...]string{"Off", "Light", "Medium", "Strong"}
var brightness = [...]int{100, 72, 48, 25}

func (l Level) String() string { return labels[l] }

func (l Level) Next() Level { return (l + 1) % Level(len(labels)) }

func Parse(label string) (Level, error) {
	for index, name := range labels {
		if name == label {
			return Level(index), nil
		}
	}
	return Off, fmt.Errorf("invalid OLED dimming level %q", label)
}

type Screen struct {
	output display.Display

	mu         sync.Mutex
	changed    chan struct{}
	level      Level
	lastInput  time.Time
	released   bool
	step       int
	last, dark *image.RGBA
}

func New(output display.Display) *Screen {
	return &Screen{output: output, changed: make(chan struct{}, 1)}
}

func (s *Screen) SetLevel(level Level) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.step != 0 {
		if err := s.output.Present(s.last); err != nil {
			return err
		}
		s.step = 0
	}
	s.level = level
	s.lastInput = time.Now()
	if level == Off {
		s.last, s.dark = nil, nil
	}
	s.notify()
	return nil
}

func (s *Screen) notify() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *Screen) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.released {
		return nil
	}
	if s.level == Off || frame == nil || frame.Bounds() != display.Bounds() {
		return s.output.Present(frame, regions...)
	}
	if s.last == nil {
		s.last = image.NewRGBA(frame.Bounds())
		draw.Draw(s.last, s.last.Bounds(), frame, frame.Bounds().Min, draw.Src)
		s.lastInput = time.Now()
		s.notify()
	} else {
		for _, region := range damage(frame, regions) {
			draw.Draw(s.last, region, frame, region.Min, draw.Src)
		}
	}
	if s.step == 0 {
		return s.output.Present(frame, regions...)
	}
	return s.presentDimmed(s.step, damage(frame, regions))
}

func damage(frame *image.RGBA, regions []image.Rectangle) []image.Rectangle {
	if len(regions) == 0 {
		return []image.Rectangle{frame.Bounds()}
	}
	return regions
}

func (s *Screen) presentDimmed(step int, regions []image.Rectangle) error {
	if s.dark == nil {
		s.dark = image.NewRGBA(s.last.Bounds())
	}
	percent := 100 - (100-brightness[s.level])*step/theme.OLEDFadeSteps
	var scales [256]uint8
	for value := range scales {
		scales[value] = uint8(value * percent / 100)
	}
	for _, region := range regions {
		region = region.Intersect(s.last.Bounds())
		for y := region.Min.Y; y < region.Max.Y; y++ {
			from := s.last.PixOffset(region.Min.X, y)
			to := s.dark.PixOffset(region.Min.X, y)
			source := s.last.Pix[from : from+4*region.Dx()]
			output := s.dark.Pix[to : to+len(source)]
			for x := 0; x < len(source); x += 4 {
				pixel, dark := source[x:x+4], output[x:x+4]
				dark[0], dark[1], dark[2], dark[3] = scales[pixel[0]], scales[pixel[1]], scales[pixel[2]], pixel[3]
			}
		}
	}
	return s.output.Present(s.dark, regions...)
}

// Filter keeps the timer independent of the screen and forwards user input.
// Service refreshes and frame updates leave the idle timer alone.
func (s *Screen) Filter(ctx context.Context, incoming <-chan input.Action, outgoing chan<- input.Action) error {
	defer close(outgoing)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	var suppressed input.Kind
	for {
		timer.Stop()
		after, err := s.advance(time.Now())
		if err != nil {
			return err
		}
		var tick <-chan time.Time
		if after > 0 {
			timer.Reset(after)
			tick = timer.C
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick:
		case <-s.changed:
		case action, ok := <-incoming:
			if !ok {
				return nil
			}
			woke, err := s.activity(time.Now())
			if err != nil {
				return err
			}
			if !action.Repeat || action.Kind != suppressed {
				suppressed = ""
			}
			if woke && navigation(action.Kind) {
				suppressed = action.Kind
			}
			if suppressed != "" {
				continue
			}
			select {
			case <-ctx.Done():
				return nil
			case outgoing <- action:
			}
		}
	}
}

func navigation(kind input.Kind) bool {
	switch kind {
	case input.Up, input.Down, input.Left, input.Right, input.OK, input.Back, input.Home, input.Menu, input.Text:
		return true
	}
	return false
}

func (s *Screen) activity(now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastInput = now
	if s.step == 0 {
		return false, nil
	}
	s.step = 0
	return true, s.output.Present(s.last)
}

func (s *Screen) advance(now time.Time) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.level == Off || s.released || s.last == nil {
		return 0, nil
	}
	begin := s.lastInput.Add(theme.OLEDIdleDelay)
	elapsed := now.Sub(begin)
	if elapsed < 0 {
		return -elapsed, nil
	}
	step := min(theme.OLEDFadeSteps, int(elapsed/theme.OLEDFadeInterval)+1)
	if step != s.step {
		if err := s.presentDimmed(step, []image.Rectangle{s.last.Bounds()}); err != nil {
			return 0, err
		}
		s.step = step
	}
	if step == theme.OLEDFadeSteps {
		return 0, nil
	}
	return begin.Add(time.Duration(step) * theme.OLEDFadeInterval).Sub(now), nil
}
