// Command drmtest checks the HDMI scanout and partial frame updates on the Pi.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/display/drm"
)

func main() {
	device := flag.String("device", "", "DRM card path, defaults to discovery")
	connector := flag.String("connector", "", "HDMI connector name, such as HDMI-A-1")
	duration := flag.Duration("duration", 12*time.Second, "Pattern display time")
	flag.Parse()
	if err := run(*device, *connector, *duration); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(device, connector string, duration time.Duration) (err error) {
	if duration <= 0 {
		return errors.New("duration must be positive")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	screen, err := drm.Open(device, connector)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, screen.Close()) }()
	fmt.Printf("Showing the %d × %d test pattern on %s for %s.\n", display.Width, display.Height, screen.Mode(), duration)
	fmt.Println("Check the red, green and blue bars and that the small square blinks.")

	frame := image.NewRGBA(display.Bounds())
	pattern(frame)
	marker := image.Rect(display.Width/2-48, display.Height/2-48, display.Width/2+48, display.Height/2+48)
	if err := screen.Present(frame); err != nil {
		return err
	}

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(duration)
	defer timer.Stop()
	white := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			return nil
		case <-ticker.C:
			ink := color.Black
			if white {
				ink = color.White
			}
			draw.Draw(frame, marker, image.NewUniform(ink), image.Point{}, draw.Src)
			white = !white
			if err := screen.Present(frame, marker); err != nil {
				return err
			}
		}
	}
}

// Use the video test primaries and secondaries. Their order makes swaps in the
// red, green and blue scanout channels easy to see.
func pattern(dst *image.RGBA) {
	bars := [...]color.RGBA{
		{255, 255, 255, 255}, {255, 255, 0, 255}, {0, 255, 255, 255},
		{0, 255, 0, 255}, {255, 0, 255, 255}, {255, 0, 0, 255}, {0, 0, 255, 255},
	}
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for i, ink := range bars {
		bar := image.Rect(i*w/len(bars), 0, (i+1)*w/len(bars), h*3/4)
		draw.Draw(dst, bar, image.NewUniform(ink), image.Point{}, draw.Src)
	}
	for x := 0; x < w; x++ {
		level := uint8(x * 255 / (w - 1))
		draw.Draw(dst, image.Rect(x, h*3/4, x+1, h), image.NewUniform(color.Gray{Y: level}), image.Point{}, draw.Src)
	}
}
