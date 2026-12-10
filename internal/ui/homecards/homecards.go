// Package homecards draws the TV launcher and its forest backdrop.
package homecards

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

//go:embed forest.jpg
var forestJPEG []byte

var hero = image.Rect(theme.Left, theme.LauncherHeroTop, theme.Right, theme.LauncherHeroTop+theme.LauncherHeroHeight)

type Screen struct {
	fonts      *text.Fonts
	forest     *image.RGBA
	sections   []home.Section
	lastOffset int
}

func New(sections []home.Section) (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	photo, err := jpeg.Decode(bytes.NewReader(forestJPEG))
	if err != nil {
		return nil, err
	}
	// Convert once so each pan frame can copy pixels directly.
	forest := image.NewRGBA(photo.Bounds())
	draw.Draw(forest, forest.Bounds(), photo, photo.Bounds().Min, draw.Src)
	return &Screen{fonts: fonts, forest: forest, sections: sections}, nil
}

func (s *Screen) Draw(dst *image.RGBA, focus int, now time.Time, elapsed time.Duration) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	s.fonts.Draw(dst, image.Pt(theme.Left, theme.HeaderBaseline), theme.HeaderSize, theme.Text, "Iglo Home")
	s.DrawTime(dst, now)
	s.lastOffset = -1
	s.DrawBackground(dst, elapsed)
	for index := range s.sections {
		s.drawCard(dst, index, focus == index)
	}
	return dst.Bounds()
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func (s *Screen) DrawBackground(dst *image.RGBA, elapsed time.Duration) image.Rectangle {
	travel := s.forest.Bounds().Dx() - hero.Dx()
	phase := 2 * math.Pi * float64(elapsed%theme.LauncherPanPeriod) / float64(theme.LauncherPanPeriod)
	// Start at the center crop and turn gradually at each end.
	offset := int(math.Round(float64(travel) * (1 + math.Sin(phase)) / 2))
	if offset == s.lastOffset {
		return image.Rectangle{}
	}
	s.lastOffset = offset
	draw.Draw(dst, hero, s.forest, image.Pt(offset, 0), draw.Src)
	return hero
}

func (s *Screen) Move(dst *image.RGBA, from, to int) []image.Rectangle {
	return []image.Rectangle{s.drawCard(dst, from, false), s.drawCard(dst, to, true)}
}

func (s *Screen) drawCard(dst *image.RGBA, index int, focused bool) image.Rectangle {
	section := s.sections[index]
	if index == home.Settings {
		area := image.Rect(theme.Right-theme.LauncherSettingsWidth, theme.LauncherSettingsTop, theme.Right, theme.LauncherSettingsBottom)
		cardSurface(dst, area, focused)
		x := (area.Min.X + area.Max.X - s.fonts.Width(theme.MinText, section.Label)) / 2
		s.fonts.Draw(dst, image.Pt(x, area.Min.Y+theme.LauncherSettingsLabel), theme.MinText, theme.Text, section.Label)
		return area
	}
	width := (hero.Dx() - (home.Settings-1)*theme.LauncherCardGap) / home.Settings
	x := theme.Left + index*(width+theme.LauncherCardGap)
	area := image.Rect(x, theme.LauncherCardTop, x+width, theme.LauncherCardBottom)
	cardSurface(dst, area, focused)
	x += theme.RowPadding
	s.fonts.Draw(dst, image.Pt(x, area.Min.Y+theme.LauncherCardLabel), theme.RailLabelSize, theme.Text, section.Label)
	s.fonts.Draw(dst, image.Pt(x, area.Min.Y+theme.LauncherCardStatus), theme.MinText, theme.Secondary, section.Status)
	return area
}

func cardSurface(dst *image.RGBA, area image.Rectangle, focused bool) {
	if focused {
		paint.Outlined(dst, area, theme.RowRadius, theme.FocusRing, theme.Focus, theme.FocusSurface)
	} else {
		paint.Rounded(dst, area, theme.RowRadius, theme.SelectedSurface)
	}
}
