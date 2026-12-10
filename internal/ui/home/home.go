package home

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/dialog"
	"github.com/NickBevers/iglo-home/internal/ui/menu"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

const (
	Films = iota
	Music
	Games
	Settings
	TileCount
)

var destinations = [TileCount]string{
	Films:    "Films and series",
	Music:    "Music",
	Games:    "Games",
	Settings: "Settings",
}

func TileLabel(index int) string {
	if index < 0 || index >= TileCount {
		return ""
	}
	return destinations[index]
}

// Screen draws the home menu and its panels into a caller-owned buffer.
type Screen struct {
	fonts *text.Fonts
}

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts: fonts}, nil
}

func (s *Screen) Draw(dst *image.RGBA, focus int, now time.Time) image.Rectangle {
	s.drawHeader(dst, "Iglo Home", now)
	menu.List(destinations[:]).Draw(dst, s.fonts, focus)
	return dst.Bounds()
}

func (s *Screen) DrawFocus(dst *image.RGBA, previous, next int) []image.Rectangle {
	return menu.List(destinations[:]).DrawFocus(dst, s.fonts, previous, next)
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func (s *Screen) DrawPanel(dst *image.RGBA, title string, lines []string, now time.Time) image.Rectangle {
	s.drawHeader(dst, title, now)
	dialog.Draw(dst, s.fonts, lines)
	return dst.Bounds()
}

func (s *Screen) drawHeader(dst *image.RGBA, title string, now time.Time) {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	topbar.Draw(dst, s.fonts, title, now)
}
