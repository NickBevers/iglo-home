package scene

import (
	"image"
	"image/color"
	"testing"
)

func TestDrawKeepsNearestSurface(t *testing.T) {
	bounds := image.Rect(0, 0, 64, 64)
	dst := image.NewRGBA(bounds)
	renderer := New(bounds)
	camera := Orbit(image.Pt(32, 32), 0, 4, 64, 0, 0)
	nearInk := color.RGBA{R: 220, A: 255}
	farInk := color.RGBA{B: 220, A: 255}
	near := Triangle{Points: [3]Point{{-1, -1, 1}, {1, -1, 1}, {0, 1, 1}}, Color: nearInk}
	far := Triangle{Points: [3]Point{{-1, -1, 0}, {1, -1, 0}, {0, 1, 0}}, Color: farInk}
	for _, order := range []Mesh{{near, far}, {far, near}} {
		renderer.Draw(dst, order, camera)
		if got := dst.RGBAAt(32, 32); got != nearInk {
			t.Fatalf("overlapping triangles show %v, want the near surface %v", got, nearInk)
		}
	}
	renderer.Draw(dst, Mesh{far}, camera)
	if got := dst.RGBAAt(32, 32); got != farInk {
		t.Fatalf("depth carried between frames: got %v, want %v", got, farInk)
	}
}
