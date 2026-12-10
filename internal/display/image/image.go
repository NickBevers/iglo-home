// Package image is an in-memory display for tests.
package image

import (
	"fmt"
	"image"
	"image/draw"
	"sync"

	"github.com/NickBevers/iglo-home/internal/display"
)

type Display struct {
	mu       sync.Mutex
	frame    *image.RGBA
	released bool
}

var _ display.Display = (*Display)(nil)

func New() *Display {
	return &Display{frame: image.NewRGBA(display.Bounds())}
}

func (d *Display) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	if frame == nil || frame.Bounds() != display.Bounds() {
		return fmt.Errorf("display needs a %dx%d frame", display.Width, display.Height)
	}
	if len(regions) == 0 {
		regions = []image.Rectangle{d.frame.Bounds()}
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.released {
		return nil
	}
	for _, region := range regions {
		region = region.Intersect(d.frame.Bounds())
		draw.Draw(d.frame, region, frame, region.Min, draw.Src)
	}
	return nil
}

func (d *Display) Release() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.released = true
	return nil
}

func (d *Display) Acquire() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.released = false
	return nil
}

// Snapshot returns an independent copy of the displayed pixels in region.
func (d *Display) Snapshot(region image.Rectangle) *image.RGBA {
	d.mu.Lock()
	defer d.mu.Unlock()
	region = region.Intersect(d.frame.Bounds())
	result := image.NewRGBA(region)
	draw.Draw(result, region, d.frame, region.Min, draw.Src)
	return result
}
