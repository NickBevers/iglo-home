// Package backdrop renders the slow forest pan behind Now Playing.
package backdrop

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

//go:embed foggy-pine.jpg
var forestJPEG []byte

type Scene struct {
	forest  *image.RGBA
	offset  image.Point
	elapsed time.Duration
}

func New() (*Scene, error) {
	photo, err := jpeg.Decode(bytes.NewReader(forestJPEG))
	if err != nil {
		return nil, err
	}
	frame := image.NewRGBA(photo.Bounds())
	draw.Draw(frame, frame.Bounds(), photo, photo.Bounds().Min, draw.Src)
	for y := 0; y < frame.Bounds().Dy(); y++ {
		for x := 0; x < frame.Bounds().Dx(); x++ {
			// Leave more room for contrast on the text and control side.
			light := theme.MusicBackdropLight - x*(theme.MusicBackdropLight-theme.MusicBackdropShade)/frame.Bounds().Dx()
			pixel := frame.PixOffset(x, y)
			for i := range 3 {
				frame.Pix[pixel+i] = uint8(int(frame.Pix[pixel+i]) * light / 100)
			}
		}
	}
	s := &Scene{forest: frame}
	s.Advance(0)
	return s, nil
}

// Advance returns whether the next frame uses a different crop.
func (s *Scene) Advance(step time.Duration) bool {
	s.elapsed = (s.elapsed + step) % theme.MusicBackdropPeriod
	angle := 2 * math.Pi * float64(s.elapsed) / float64(theme.MusicBackdropPeriod)
	dx := (s.forest.Bounds().Dx() - theme.Width) / 2
	dy := (s.forest.Bounds().Dy() - theme.Height) / 2
	offset := image.Pt(dx+int(math.Round(math.Sin(angle)*float64(dx))), dy+int(math.Round(math.Cos(angle)*float64(dy))))
	changed := offset != s.offset
	s.offset = offset
	return changed
}

func (s *Scene) Draw(dst *image.RGBA, area image.Rectangle) {
	draw.Draw(dst, area, s.forest, area.Min.Add(s.offset), draw.Src)
}
