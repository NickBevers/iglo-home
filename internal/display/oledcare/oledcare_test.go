package oledcare

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestDimPreservesChangesAndRestoresOriginal(t *testing.T) {
	backend := imagedisplay.New()
	screen := New(backend)
	if err := screen.SetOLEDSettings(Strong, false); err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(display.Bounds())
	pixel := color.RGBA{R: 240, G: 160, B: 80, A: 255}
	frame.SetRGBA(0, 0, pixel)
	if err := screen.Present(frame); err != nil {
		t.Fatal(err)
	}
	last := screen.lastInput
	region := image.Rect(0, 0, 1, 1)
	at := func() color.RGBA { return backend.Snapshot(region).RGBAAt(0, 0) }
	if _, err := screen.advance(last.Add(theme.OLEDIdleDelay - time.Second)); err != nil || at() != pixel {
		t.Fatalf("changed before idle timeout: color %v, error %v", at(), err)
	}
	if _, err := screen.advance(last.Add(theme.OLEDIdleDelay + time.Second)); err != nil || at() != (color.RGBA{60, 40, 20, 255}) {
		t.Fatalf("strong dim: color %v, error %v", at(), err)
	}
	pixel = color.RGBA{R: 200, G: 100, B: 40, A: 255}
	frame.SetRGBA(0, 0, pixel)
	if err := screen.Present(frame, region); err != nil || at() != (color.RGBA{50, 25, 10, 255}) || screen.lastInput != last {
		t.Fatalf("partial update while dimmed: color %v, error %v", at(), err)
	}
	if woke, err := screen.activity(last.Add(2 * time.Minute)); !woke || err != nil || at() != pixel {
		t.Fatalf("wake: %v, color %v, error %v", woke, at(), err)
	}
}

func TestWakeConsumesNavigationAndRepeats(t *testing.T) {
	backend := imagedisplay.New()
	screen := New(backend)
	if err := screen.SetOLEDSettings(Medium, false); err != nil {
		t.Fatal(err)
	}
	if err := screen.Present(image.NewRGBA(display.Bounds())); err != nil {
		t.Fatal(err)
	}
	screen.lastInput = time.Now().Add(-2 * time.Minute)
	if _, err := screen.advance(time.Now()); err != nil {
		t.Fatal(err)
	}
	incoming := make(chan input.Action, 3)
	outgoing := make(chan input.Action, 3)
	incoming <- input.Action{Kind: input.OK}
	incoming <- input.Action{Kind: input.OK, Repeat: true}
	incoming <- input.Action{Kind: input.OK}
	close(incoming)
	if err := screen.Filter(context.Background(), incoming, outgoing); err != nil {
		t.Fatal(err)
	}
	action, ok := <-outgoing
	if !ok || action.Kind != input.OK || action.Repeat || len(outgoing) != 0 {
		t.Fatalf("expected only the second distinct OK, got %+v and %d more", action, len(outgoing))
	}
}

// The press that only woke the TV can become a held one. That neither wakes it
// again nor ends anything. In a game it passes.
func TestHeldHome(t *testing.T) {
	for name, dimmed := range map[string]bool{"dimmed": true, "awake": false} {
		t.Run(name, func(t *testing.T) {
			screen := New(imagedisplay.New())
			if err := screen.SetOLEDSettings(Medium, false); err != nil {
				t.Fatal(err)
			}
			if err := screen.Present(image.NewRGBA(display.Bounds())); err != nil {
				t.Fatal(err)
			}
			incoming, outgoing := make(chan input.Action, 3), make(chan input.Action, 3)
			incoming <- input.Action{Kind: input.HomeHeld}
			close(incoming)
			before := time.Now().Add(-time.Second)
			if screen.lastInput = before; dimmed {
				before = time.Now().Add(-2 * time.Minute)
				screen.lastInput = before
				if _, err := screen.advance(time.Now()); err != nil {
					t.Fatal(err)
				}
				incoming = make(chan input.Action, 3)
				incoming <- input.Action{Kind: input.Home, Source: input.ControllerMode}
				incoming <- input.Action{Kind: input.HomeHeld}
				close(incoming)
			}
			if err := screen.Filter(t.Context(), incoming, outgoing); err != nil {
				t.Fatal(err)
			}
			if got := len(outgoing); dimmed && got != 0 || !dimmed && got != 1 {
				t.Errorf("%d actions went on", got)
			}
			if !dimmed && !screen.lastInput.Equal(before) {
				t.Error("counts as a new key")
			}
		})
	}
}

func TestDimSuspendsWhileDisplayIsReleased(t *testing.T) {
	screen := New(imagedisplay.New())
	if err := screen.SetOLEDSettings(Strong, false); err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(display.Bounds())
	if err := screen.Present(frame); err != nil {
		t.Fatal(err)
	}
	if err := screen.Release(); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if next, err := screen.advance(later); next != 0 || err != nil || screen.step != 0 {
		t.Fatalf("idle timer ran during playback: delay %v, error %v, step %d", next, err, screen.step)
	}
	if err := screen.Acquire(); err != nil {
		t.Fatal(err)
	}
	if err := screen.Present(frame); err != nil {
		t.Fatal(err)
	}
	if next, err := screen.advance(screen.lastInput); next != theme.OLEDIdleDelay || err != nil {
		t.Fatalf("first menu frame did not reset the idle period: delay %v, error %v", next, err)
	}
}

type playbackBackend struct {
	*imagedisplay.Display
	hdrReleased bool
	hidden      int
}

func (b *playbackBackend) PlaybackMode(float64) (string, string, string) {
	return "3840x2160@24", "/dev/dri/card0", "HDMI-A-1"
}
func (b *playbackBackend) ReleaseWithFrame(*image.RGBA) error { return b.Release() }
func (b *playbackBackend) ReleaseHDRFrame(*image.RGBA, display.HDRSignal) error {
	b.hdrReleased = true
	return b.Release()
}
func (b *playbackBackend) UpdateReleasedFrame(*image.RGBA)               {}
func (b *playbackBackend) PresentHidden(*image.RGBA, ...image.Rectangle) { b.hidden++ }

func TestDecoratorMaintainsHDRPlaybackInterfaces(t *testing.T) {
	backend := &playbackBackend{Display: imagedisplay.New()}
	screen := New(backend)
	output, ok := screen.Output().(playbackDisplay)
	if !ok {
		t.Fatal("DRM hardware capabilities were lost")
	}
	if mode, device, connector := output.PlaybackMode(24); mode != "3840x2160@24" || device != "/dev/dri/card0" || connector != "HDMI-A-1" {
		t.Fatalf("unexpected playback mode %q, %q, %q", mode, device, connector)
	}
	if err := output.ReleaseHDRFrame(image.NewRGBA(display.Bounds()), display.PQ); err != nil || !backend.hdrReleased || !screen.released {
		t.Fatalf("HDR playback did not release the display: %v", err)
	}
	if output.PresentHidden(image.NewRGBA(display.Bounds()), display.Bounds()); backend.hidden != 1 {
		t.Fatal("the frame to come back to is lost")
	}
	if err := output.Acquire(); err != nil || screen.released {
		t.Fatalf("could not restore the menu display: %v", err)
	}
}

func TestDarkIdleScreen(t *testing.T) {
	for _, level := range []Level{Strong, Off} {
		t.Run(level.String(), func(t *testing.T) {
			backend := imagedisplay.New()
			screen := New(backend)
			if err := screen.SetOLEDSettings(level, true); err != nil {
				t.Fatal(err)
			}
			frame := image.NewRGBA(display.Bounds())
			frame.SetRGBA(0, 0, theme.Text)
			if err := screen.Present(frame); err != nil {
				t.Fatal(err)
			}
			at := func(x, y int) color.RGBA { return backend.Snapshot(image.Rect(x, y, x+1, y+1)).RGBAAt(x, y) }
			start := screen.lastInput.Add(5 * time.Minute)
			if after, err := screen.advance(start.Add(-time.Second)); err != nil || after != time.Second || at(0, 0) == theme.OLEDBlack {
				t.Fatalf("before idle: %v, %v, %v", after, err, at(0, 0))
			}
			if after, err := screen.advance(start); err != nil || after != 30*time.Second || at(0, 0) != theme.OLEDBlack {
				t.Fatalf("idle: %v, %v, %v", after, err, at(0, 0))
			}
			x, y := theme.Width/2, theme.Height/2
			if at(x, y) != theme.OLEDMark {
				t.Fatal("missing center mark")
			}
			frame.SetRGBA(0, 0, theme.Focus)
			if err := screen.Present(frame, image.Rect(0, 0, 1, 1)); err != nil || at(0, 0) != theme.OLEDBlack {
				t.Fatalf("background update leaked: %v", err)
			}
			if _, err := screen.advance(start.Add(30 * time.Second)); err != nil || at(x, y) != theme.OLEDBlack {
				t.Fatalf("old mark still visible: %v", err)
			}
			if at(screen.mark.Min.X+theme.OLEDMarkWidth/2, screen.mark.Min.Y+theme.OLEDMarkHeight/2) != theme.OLEDMark {
				t.Fatal("missing new mark")
			}
			if woke, err := screen.activity(start.Add(time.Minute)); !woke || err != nil || at(0, 0) != theme.Focus {
				t.Fatalf("wake did not restore latest frame: %v, %v", woke, err)
			}
			if since := time.Since(screen.Woken()); since > time.Minute {
				t.Fatal("the wake was not recorded", since)
			}
		})
	}
}
