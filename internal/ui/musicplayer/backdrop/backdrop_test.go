package backdrop

import (
	"bytes"
	"image"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
)

func TestBackdropPanKeepsPartialRedrawsAligned(t *testing.T) {
	scene, err := New()
	if err != nil {
		t.Fatal(err)
	}
	full := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
	scene.Draw(full, full.Bounds())
	before := scene.offset
	for range 8 {
		scene.Advance(theme.MusicBackdropFrame)
	}
	if before == scene.offset {
		t.Fatal("the scene did not move")
	}
	crop := image.Rectangle{Min: scene.offset, Max: scene.offset.Add(full.Bounds().Size())}
	if !crop.In(scene.forest.Bounds()) {
		t.Fatal("the animated crop leaves the photo")
	}
	area := image.Rect(52, 48, 144, 108)
	patch := image.NewRGBA(area)
	scene.Draw(patch, area)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		offset := scene.forest.PixOffset(scene.offset.X+area.Min.X, scene.offset.Y+y)
		actual := patch.PixOffset(area.Min.X, y)
		size := 4 * area.Dx()
		if !bytes.Equal(patch.Pix[actual:actual+size], scene.forest.Pix[offset:offset+size]) {
			t.Fatal("a small redraw used a different crop from the full frame")
		}
	}
}

func BenchmarkBackdropFrame(b *testing.B) {
	scene, err := New()
	if err != nil {
		b.Fatal(err)
	}
	frame := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
	b.ReportAllocs()
	for b.Loop() {
		scene.Advance(theme.MusicBackdropFrame)
		scene.Draw(frame, frame.Bounds())
	}
}
