// Package homecards draws the TV Dashboard and its forest backdrop.
package homecards

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

//go:embed forest.jpg
var forestJPEG []byte

var header = image.Rect(theme.Left, 0, theme.Right, theme.DashboardHeaderHeight)

type Screen struct {
	fonts      *text.Fonts
	icons      *brandicon.Set
	forest     *image.RGBA
	sections   []home.Section
	lastOffset int
}

func New(sections []home.Section) (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return nil, err
	}
	photo, err := jpeg.Decode(bytes.NewReader(forestJPEG))
	if err != nil {
		return nil, err
	}
	forest := image.NewRGBA(image.Rect(0, 0, photo.Bounds().Dx(), header.Dy()))
	draw.Draw(forest, forest.Bounds(), photo, image.Pt(0, (photo.Bounds().Dy()-header.Dy())/2), draw.Src)
	for y := 0; y < forest.Rect.Dy(); y++ {
		strength := theme.DashboardForestStrength * (forest.Rect.Dy() - y) / forest.Rect.Dy()
		for x := 0; x < forest.Rect.Dx(); x++ {
			ink := forest.RGBAAt(x, y)
			forest.SetRGBA(x, y, color.RGBA{
				R: blend(ink.R, theme.Background.R, strength),
				G: blend(ink.G, theme.Background.G, strength),
				B: blend(ink.B, theme.Background.B, strength),
				A: 255,
			})
		}
	}
	return &Screen{fonts: fonts, icons: icons, forest: forest, sections: sections}, nil
}

func blend(top, bottom uint8, alpha int) uint8 {
	return uint8((int(top)*alpha + int(bottom)*(255-alpha)) / 255)
}

func (s *Screen) Draw(dst *image.RGBA, content Content, focus int, now time.Time, elapsed time.Duration) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	s.DrawHeader(dst, focus, now, elapsed, true)
	for index := home.Films; index < home.Settings; index++ {
		s.drawApp(dst, content, index, focus == index)
	}
	s.DrawMusic(dst, content.Music, focus)
	s.DrawShelf(dst, content, focus)
	return dst.Bounds()
}

func (s *Screen) DrawHeader(dst *image.RGBA, focus int, now time.Time, elapsed time.Duration, force bool) image.Rectangle {
	travel := s.forest.Bounds().Dx() - header.Dx()
	phase := 2 * math.Pi * float64(elapsed%theme.DashboardPanPeriod) / float64(theme.DashboardPanPeriod)
	offset := int(math.Round(float64(travel) * (1 + math.Sin(phase)) / 2))
	if !force && offset == s.lastOffset {
		return image.Rectangle{}
	}
	s.lastOffset = offset
	draw.Draw(dst, header, s.forest, image.Pt(offset, 0), draw.Src)
	brand := image.Pt(theme.Left, theme.HeaderBaseline-(theme.DashboardBrandSize+theme.RailLabelSize*2/3)/2)
	s.drawIcon(dst, brand, theme.DashboardBrandSize, brandicon.Home)
	s.fonts.Draw(dst, image.Pt(theme.Left+theme.DashboardBrandSize+theme.DashboardBrandGap, theme.HeaderBaseline), theme.RailLabelSize, theme.Text, "Iglo Home")

	button := settingsBounds()
	surface(dst, button, focus == home.Settings, theme.SelectedSurface)
	icon := image.Pt(button.Min.X+theme.DashboardPaneInset, button.Min.Y+(button.Dy()-theme.DashboardIconSize)/2)
	s.drawIcon(dst, icon, theme.DashboardIconSize, brandicon.Settings)
	s.fonts.Draw(dst, icon.Add(image.Pt(theme.DashboardIconSize+12, theme.DashboardIconSize/2+theme.MinText/3)), theme.MinText, theme.Text, "Settings")
	clock := now.Format(theme.ClockFormat)
	x := button.Min.X - theme.DateGap - s.fonts.Width(theme.ClockSize, clock)
	s.fonts.Draw(dst, image.Pt(x, theme.HeaderBaseline-5), theme.ClockSize, theme.Text, clock)
	date := now.Format(theme.DateFormat)
	x -= theme.DateGap + s.fonts.Width(theme.DateSize, date)
	s.fonts.Draw(dst, image.Pt(x, theme.HeaderBaseline-5), theme.DateSize, theme.Secondary, date)
	return header
}

func settingsBounds() image.Rectangle {
	return image.Rect(theme.Right-theme.DashboardSettingsWidth, theme.DashboardSettingsTop, theme.Right, theme.DashboardSettingsBottom)
}

func (s *Screen) Move(dst *image.RGBA, content Content, from, to int, now time.Time, elapsed time.Duration) []image.Rectangle {
	var damage []image.Rectangle
	for _, index := range [2]int{from, to} {
		switch {
		case index < home.Settings:
			damage = append(damage, s.drawApp(dst, content, index, index == to))
		case index == home.Settings:
			damage = append(damage, s.DrawHeader(dst, to, now, elapsed, true))
		case index == NowPlaying:
			damage = append(damage, s.DrawMusic(dst, content.Music, to))
		case len(content.Resume) > 0:
			damage = append(damage, s.drawResume(dst, content.Resume[index-FirstResume], index-FirstResume, shelfOffset(content), index == to))
		default:
			damage = append(damage, s.DrawShelf(dst, content, to))
		}
	}
	return damage
}

func (s *Screen) DrawFilms(dst *image.RGBA, content Content, focus int) []image.Rectangle {
	return []image.Rectangle{s.drawApp(dst, content, home.Films, focus == home.Films), s.DrawShelf(dst, content, focus)}
}

func (s *Screen) drawApp(dst *image.RGBA, content Content, index int, focused bool) image.Rectangle {
	width := (header.Dx() - (home.Settings-1)*theme.DashboardCardGap) / home.Settings
	x := theme.Left + index*(width+theme.DashboardCardGap)
	area := image.Rect(x, theme.DashboardCardTop, x+width, theme.DashboardCardBottom)
	surface(dst, area, focused, theme.SelectedSurface)
	section := s.sections[index]
	label := section.Status
	ink := theme.Secondary
	switch index {
	case home.Films:
		switch content.Library {
		case Connected:
			label = "Browse library"
			if len(content.Resume) > 0 {
				label = "Continue watching"
			}
		case Loading:
			label = "Connecting to library"
		case SignIn:
			label = "Sign in to Jellyfin"
			if !content.jellyfin() {
				label = "Pair with " + content.service()
			}
		case Disconnected:
			label, ink = content.service()+" disconnected", theme.DashboardOffline
		}
	case home.Music:
		if section.Ready {
			label = "Library and queue"
		}
	}
	inner := area.Inset(theme.DashboardPaneInset)
	appIcons := [...]brandicon.Icon{home.Films: brandicon.Films, home.Music: brandicon.Music, home.Games: brandicon.Games}
	icon := image.Pt(inner.Max.X-theme.DashboardIconSize, area.Min.Y+theme.DashboardCardTitle-(theme.DashboardIconSize+theme.RailLabelSize*2/3)/2)
	s.drawIcon(dst, icon, theme.DashboardIconSize, appIcons[index])
	titleBox := inner
	titleBox.Max.X -= theme.DashboardIconSize + theme.DashboardChipPadding
	s.line(dst, titleBox, area.Min.Y+theme.DashboardCardTitle, theme.RailLabelSize, theme.Text, section.Label)
	s.line(dst, inner, area.Min.Y+theme.DashboardCardDetail, theme.MinText, ink, label)
	return area
}

func surface(dst *image.RGBA, area image.Rectangle, focused bool, fill color.RGBA) {
	paint.Fill(dst, area, theme.Background)
	border, width := theme.DashboardBorder, theme.HintCapBorder
	if focused {
		border, width = theme.Focus, theme.FocusRing
		if fill == theme.SelectedSurface {
			fill = theme.FocusSurface
		}
	}
	paint.Outlined(dst, area, theme.RowRadius, width, border, fill)
}

func (s *Screen) center(dst *image.RGBA, box image.Rectangle, baseline, size int, label string) {
	x := (box.Dx() - s.fonts.Width(size, label)) / 2
	s.fonts.Draw(dst, image.Pt(box.Min.X+x, baseline), size, theme.Text, label)
}

func (s *Screen) line(dst *image.RGBA, box image.Rectangle, baseline, size int, ink color.RGBA, label string) {
	if s.fonts.Width(size, label) > box.Dx() {
		runes := []rune(label)
		for len(runes) > 0 && s.fonts.Width(size, string(runes)+"…") > box.Dx() {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + "…"
	}
	s.fonts.Draw(dst.SubImage(box).(*image.RGBA), image.Pt(box.Min.X, baseline), size, ink, label)
}
