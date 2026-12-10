package drm

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
)

func TestCopyPixels(t *testing.T) {
	bounds := image.Rect(0, 0, 3, 2)
	src := image.NewRGBA(bounds)
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x + 1), G: 3, B: uint8(y + 4), A: 255})
		}
	}
	// The driver can pad rows. Do not copy padding or pixels outside damage.
	for _, swap := range []bool{false, true} {
		dst := &image.RGBA{Pix: bytes.Repeat([]byte{0x80}, 40), Stride: 20, Rect: bounds}
		copyPixels(dst, src, image.Rect(1, -3, 5, 2), swap)
		for y := 0; y < 2; y++ {
			for x := 0; x < 5; x++ {
				want := color.RGBA{0x80, 0x80, 0x80, 0x80}
				if x == 1 || x == 2 {
					want = src.RGBAAt(x, y)
					if swap {
						want.R, want.B = want.B, want.R
					}
				}
				i := y*dst.Stride + x*4
				got := color.RGBA{dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3]}
				if got != want {
					t.Errorf("swap=%t at (%d,%d): got %v, want %v", swap, x, y, got, want)
				}
			}
		}
	}
}

func BenchmarkScanoutCopies(b *testing.B) {
	for name, damage := range map[string]image.Rectangle{
		"full": display.Bounds(),
		"row":  image.Rect(100, 200, 620, 320),
	} {
		b.Run(name, func(b *testing.B) {
			frame := image.NewRGBA(display.Bounds())
			a := image.NewRGBA(display.Bounds())
			c := image.NewRGBA(display.Bounds())
			b.ReportAllocs()
			b.SetBytes(int64(damage.Dx() * damage.Dy() * 4 * 2))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copyPixels(a, frame, damage, false)
				copyPixels(c, a, damage, false)
			}
		})
	}
}
