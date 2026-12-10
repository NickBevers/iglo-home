package home

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/dialog"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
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
	Films:    {Label: "Films and series", Icon: tilerow.Film, Accent: theme.FilmAccent, AccentSurface: theme.FilmSurface},
	Music:    {Label: "Music", Icon: tilerow.Music, Accent: theme.MusicAccent, AccentSurface: theme.MusicSurface},
	Games:    {Label: "Games", Icon: tilerow.Games, Accent: theme.GamesAccent, AccentSurface: theme.GamesSurface},
	Settings: {Label: "Settings", Icon: tilerow.Settings, Accent: theme.SettingsAccent, AccentSurface: theme.SettingsSurface},
}

func TileLabel(index int) string {
	if index < 0 || index >= TileCount {
		return ""
	}
	return tiles[index].Label
}

// Screen draws the home screen and its panels into a caller-owned buffer.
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
	paint.Fill(dst, dst.Bounds(), theme.Background)
	topbar.Draw(dst, s.fonts, now)
	tilerow.Row(tiles[:]).Draw(dst, s.fonts, focus)
	return dst.Bounds()
}

func (s *Screen) DrawFocus(dst *image.RGBA, previous, next int) []image.Rectangle {
	return tilerow.Row(tiles[:]).DrawFocus(dst, s.fonts, previous, next)
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func (s *Screen) DrawPanel(dst *image.RGBA, title string, lines []string, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	topbar.Draw(dst, s.fonts, now)
	dialog.Draw(dst, s.fonts, title, lines)
	return dst.Bounds()
}
