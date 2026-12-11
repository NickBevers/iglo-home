// Package loading draws the indicator shown while the video player opens a file.
package loading

import (
	"image"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Indicator struct {
	frame   *image.RGBA
	spinner *image.RGBA
	center  image.Point
	step    int
}

func New() (*Indicator, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	x, y := theme.Width/2, theme.Height/2
	bounds := image.Rect(x-theme.LoadingWidth/2, y-theme.LoadingHeight/2,
		x+theme.LoadingWidth/2, y+theme.LoadingHeight/2)
	frame := image.NewRGBA(bounds)
	paint.Fill(frame, bounds, theme.LoadingBackground)
	label := "Starting playback…"
	baseline := y + theme.LoadingLabelOffset
	fonts.Draw(frame, image.Pt(x-fonts.Width(theme.LoadingTextSize, label)/2, baseline), theme.LoadingTextSize, theme.Text, label)

	center := image.Pt(x, y-theme.LoadingSpinnerOffset)
	spinnerBounds := image.Rectangle{Min: center, Max: center}.Inset(-theme.LoadingSpinnerSize / 2)
	indicator := &Indicator{frame: frame, spinner: frame.SubImage(spinnerBounds).(*image.RGBA), center: center}
	indicator.drawSpinner()
	return indicator, nil
}

func (i *Indicator) Frame() *image.RGBA { return i.frame }

func (i *Indicator) Advance() *image.RGBA {
	i.step = (i.step + 1) % theme.LoadingSpinnerSteps
	i.drawSpinner()
	return i.spinner
}

func (i *Indicator) drawSpinner() {
	paint.Fill(i.spinner, i.spinner.Bounds(), theme.LoadingBackground)
	for n := range theme.LoadingSpinnerSteps {
		angle := 2 * math.Pi * float64(n) / theme.LoadingSpinnerSteps
		point := func(radius int) image.Point {
			return i.center.Add(image.Pt(int(float64(radius)*math.Sin(angle)), -int(float64(radius)*math.Cos(angle))))
		}
		ink := theme.LoadingSpinnerTrack
		switch (i.step - n + theme.LoadingSpinnerSteps) % theme.LoadingSpinnerSteps {
		case 0:
			ink = theme.Focus
		case 1, 2:
			ink = theme.Secondary
		}
		paint.Stroke(i.spinner, point(theme.LoadingSpinnerInner), point(theme.LoadingSpinnerOuter), theme.LoadingSpinnerStroke, ink)
	}
}
