// Package display defines how the menu sends frames to a screen.
package display

import "image"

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
