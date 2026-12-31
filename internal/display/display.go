// Package display defines how the menu sends frames to a screen.
package display

import (
	"image"
	"time"
)

const (
	Width  = 1920
	Height = 1080
)

// Bounds is the fixed size of the menu framebuffer.
func Bounds() image.Rectangle {
	return image.Rect(0, 0, Width, Height)
}

// Display presents changes from a full size RGBA framebuffer. Present copies
// the supplied regions before returning, so callers may reuse the framebuffer.
// An empty list of regions presents the whole frame. While released, a display
// can ignore frames. The caller repaints the whole frame after Acquire.
type Display interface {
	Present(frame *image.RGBA, regions ...image.Rectangle) error
	Release() error
	Acquire() error
}

// ShownAt is when the last frame that Present gave to a display became visible.
// Some displays go on working after that, and say so with Shown.
func ShownAt(screen Display) time.Time {
	if screen, ok := screen.(interface{ Shown() time.Time }); ok {
		return screen.Shown()
	}
	return time.Now()
}
