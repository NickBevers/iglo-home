// Package loading draws the screen shown while the video player opens a file.
package loading

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Details struct {
	Title, Series   string
	Status          string
	HideControls    bool
	Season, Episode int
	Resume          time.Duration
	Artwork         image.Image
}

type Indicator struct {
	spinner, background, track *image.RGBA
	ring                       []ringPixel
	step                       int
}

type ringPixel struct {
	x, y, angle int
}

func New(details Details, now time.Time) (*image.RGBA, *Indicator, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, nil, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return nil, nil, err
	}
	frame := image.NewRGBA(display.Bounds())
	paint.Fill(frame, frame.Bounds(), theme.Background)
	if details.Artwork != nil {
		artwork.Fill(frame, details.Artwork)
		shade := uint8(theme.LoadingBackdropShade)
		dim := image.NewUniform(color.RGBA{
			R: uint8(int(theme.Background.R) * int(shade) / 255),
			G: uint8(int(theme.Background.G) * int(shade) / 255),
			B: uint8(int(theme.Background.B) * int(shade) / 255),
			A: shade,
		})
		draw.Draw(frame, frame.Bounds(), dim, image.Point{}, draw.Over)
	}

	center := theme.Width / 2
	write := func(y, size int, ink color.RGBA, label string) {
		fonts.Draw(frame, image.Pt(center-fonts.Width(size, label)/2, y), size, ink, label)
	}
	clock := now.Format(theme.ClockFormat)
	fonts.Draw(frame, image.Pt(theme.Right-fonts.Width(theme.ClockSize, clock), theme.HeaderBaseline),
		theme.ClockSize, theme.Text, clock)
	if details.Series != "" {
		series := fit(fonts, theme.StatusSize, theme.HeaderWidth, details.Series)
		fonts.Draw(frame, image.Pt(theme.Left, theme.HeaderBaseline), theme.StatusSize, theme.Secondary, series)
	}
	if metadata := details.metadata(); metadata != "" {
		write(theme.LoadingMetadataY, theme.MinText, theme.Focus, metadata)
	}
	title := details.Title
	if title == "" {
		title = "Starting playback"
	}
	lines := fonts.Wrap(theme.LoadingTitleSize, theme.LoadingTitleWidth, title)
	if len(lines) > 2 {
		lines = []string{lines[0], lines[1] + "…"}
	}
	for i, line := range lines {
		write(theme.LoadingTitleBaseline+i*theme.LoadingTitleLine, theme.LoadingTitleSize, theme.Text,
			fit(fonts, theme.LoadingTitleSize, theme.LoadingTitleWidth, line))
	}
	status := details.Status
	if status == "" {
		status = "Preparing video stream…"
	}
	write(theme.LoadingStatusY, theme.MinText, theme.Secondary, status)
	if !details.HideControls {

		button := centered(theme.LoadingCancelY, theme.LoadingCancelWidth, theme.LoadingCancelHeight)
		paint.Outlined(frame, button, theme.RowRadius, theme.FocusRing, theme.Focus, theme.FocusSurface)
		label := "Cancel"
		labelWidth := fonts.Width(theme.MinText, label)
		left := center - (theme.LoadingCancelArrow+theme.LoadingCancelArrowGap+labelWidth)/2
		middle := (button.Min.Y + button.Max.Y) / 2
		arrowTip := image.Pt(left, middle)
		arrowEnd := arrowTip.Add(image.Pt(theme.LoadingCancelArrow, 0))
		for _, delta := range []image.Point{
			{X: theme.LoadingCancelArrow / 2, Y: -theme.LoadingCancelArrow / 2},
			{X: theme.LoadingCancelArrow / 2, Y: theme.LoadingCancelArrow / 2},
		} {
			paint.Stroke(frame, arrowTip, arrowTip.Add(delta), theme.LoadingCancelStroke, theme.Focus)
		}
		paint.Stroke(frame, arrowTip, arrowEnd, theme.LoadingCancelStroke, theme.Focus)
		fonts.Draw(frame, arrowEnd.Add(image.Pt(theme.LoadingCancelArrowGap, theme.MinText/3)), theme.MinText, theme.Text, label)
	}

	diameter := 2 * theme.LoadingSpinnerRadius
	spinner := centered(theme.LoadingSpinnerY-theme.LoadingSpinnerRadius, diameter, diameter)
	mark := centered(theme.LoadingSpinnerY-theme.LoadingBrandSize/2, theme.LoadingBrandSize, theme.LoadingBrandSize)
	icons.Draw(frame, mark, brandicon.Home)
	track := centered(theme.LoadingTrackY, theme.LoadingTrackWidth, theme.LoadingTrackHeight)
	indicator := &Indicator{spinner: image.NewRGBA(spinner), background: image.NewRGBA(spinner), track: image.NewRGBA(track)}
	draw.Draw(indicator.background, spinner, frame, spinner.Min, draw.Src)
	innerRadius := float64(theme.LoadingSpinnerRadius - theme.LoadingSpinnerStroke)
	for y := spinner.Min.Y; y < spinner.Max.Y; y++ {
		for x := spinner.Min.X; x < spinner.Max.X; x++ {
			dx, dy := float64(x-center), float64(y-theme.LoadingSpinnerY)
			distance := dx*dx + dy*dy
			if distance >= innerRadius*innerRadius && distance < theme.LoadingSpinnerRadius*theme.LoadingSpinnerRadius {
				angle := int(math.Atan2(dy, dx)*180/math.Pi) + 360
				indicator.ring = append(indicator.ring, ringPixel{x, y, angle})
			}
		}
	}
	indicator.draw()
	draw.Draw(frame, spinner, indicator.spinner, spinner.Min, draw.Src)
	if !details.HideControls {
		draw.Draw(frame, track, indicator.track, track.Min, draw.Src)
	}
	return frame, indicator, nil
}

func fit(fonts *text.Fonts, size, width int, label string) string {
	if fonts.Width(size, label) <= width {
		return label
	}
	characters := []rune(label)
	for len(characters) > 0 && fonts.Width(size, string(characters)+"…") > width {
		characters = characters[:len(characters)-1]
	}
	return string(characters) + "…"
}

func centered(y, width, height int) image.Rectangle {
	left := (theme.Width - width) / 2
	return image.Rect(left, y, left+width, y+height)
}

func (d Details) metadata() string {
	label := ""
	if d.Episode > 0 {
		label = fmt.Sprintf("Season %d · Episode %d", d.Season, d.Episode)
	}
	if d.Resume > 0 {
		if label != "" {
			label += " · "
		}
		seconds := int64(d.Resume / time.Second)
		if seconds >= 3600 {
			label += fmt.Sprintf("Resuming at %d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
		} else {
			label += fmt.Sprintf("Resuming at %d:%02d", seconds/60, seconds%60)
		}
	}
	return label
}

func (i *Indicator) Advance() [2]*image.RGBA {
	i.step = (i.step + 1) % (360 / theme.LoadingSpinnerStep)
	i.draw()
	return [2]*image.RGBA{i.spinner, i.track}
}

func (i *Indicator) draw() {
	draw.Draw(i.spinner, i.spinner.Bounds(), i.background, i.spinner.Bounds().Min, draw.Src)
	for _, p := range i.ring {
		ink := theme.LoadingSpinnerTrack
		if (p.angle-i.step*theme.LoadingSpinnerStep+360)%360 < theme.LoadingSpinnerArc {
			ink = theme.Focus
		}
		i.spinner.SetRGBA(p.x, p.y, ink)
	}
	track := i.track.Bounds()
	paint.Fill(i.track, track, theme.LoadingSpinnerTrack)
	travel := track.Dx() - theme.LoadingTrackSegment
	phase := float64(i.step*theme.LoadingSpinnerStep) * math.Pi / 180
	x := track.Min.X + int(float64(travel)*(1-math.Cos(phase))/2)
	paint.Fill(i.track, image.Rect(x, track.Min.Y, x+theme.LoadingTrackSegment, track.Max.Y), theme.Focus)
}
