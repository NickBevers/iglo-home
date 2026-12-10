package home

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/jpeg"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/dialog"
	"github.com/NickBevers/iglo-home/internal/ui/igloo"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/tilerow"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

const (
	Films = iota
	Music
	Games
	Settings
	TileCount
)

var tiles = [TileCount]tilerow.Tile{
	Films:    {Label: "Films and series", Icon: tilerow.Film},
	Music:    {Label: "Music", Icon: tilerow.Music},
	Games:    {Label: "Games", Icon: tilerow.Games},
	Settings: {Label: "Settings", Icon: tilerow.Settings},
}

//go:embed aurora.jpg
var aurora []byte

func TileLabel(index int) string {
	if index < 0 || index >= TileCount {
		return ""
	}
	return tiles[index].Label
}

// Screen draws the home screen and its panels into a caller-owned buffer.
type Screen struct {
	fonts    *text.Fonts
	backdrop *image.RGBA
	igloo    *igloo.View
}

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	photo, err := jpeg.Decode(bytes.NewReader(aurora))
	if err != nil {
		return nil, err
	}
	backdrop := image.NewRGBA(photo.Bounds())
	draw.Draw(backdrop, backdrop.Bounds(), photo, photo.Bounds().Min, draw.Src)
	return &Screen{fonts: fonts, backdrop: backdrop, igloo: igloo.New()}, nil
}

func (s *Screen) Draw(dst *image.RGBA, focus int, now time.Time) image.Rectangle {
	draw.Draw(dst, dst.Bounds(), s.backdrop, dst.Bounds().Min, draw.Src)
	s.igloo.Draw(dst, float64(focus))
	s.fonts.Draw(dst, image.Pt(theme.SafeX, theme.HomeTitleBaseline), theme.HomeTitleSize, theme.Text, "Iglo Home")
	s.DrawTime(dst, now)
	tilerow.Row(tiles[:]).Draw(dst, s.backdrop, s.fonts, focus)
	return dst.Bounds()
}

func (s *Screen) DrawFocus(dst *image.RGBA, previous, next int) []image.Rectangle {
	return tilerow.Row(tiles[:]).DrawFocus(dst, s.backdrop, s.fonts, previous, next)
}

func (s *Screen) DrawOrbit(dst *image.RGBA, position float64) image.Rectangle {
	view := s.igloo.Bounds
	draw.Draw(dst, view, s.backdrop, view.Min, draw.Src)
	s.igloo.Draw(dst, position)
	return view
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func (s *Screen) DrawPanel(dst *image.RGBA, focus int, title string, lines []string, now time.Time) image.Rectangle {
	draw.Draw(dst, dst.Bounds(), s.backdrop, dst.Bounds().Min, draw.Src)
	s.igloo.Draw(dst, float64(focus))
	topbar.Draw(dst, s.fonts, now)
	dialog.Draw(dst, s.fonts, title, lines)
	return dst.Bounds()
}
