package theme

import (
	"image/color"

	"github.com/NickBevers/iglo-home/internal/display"
)

const (
	Width  = display.Width
	Height = display.Height
	SafeX  = Width / 20
	SafeY  = Height / 20

	BodySize  = 32
	TitleSize = 48
	BrandSize = 42
	ClockSize = 36

	TopBarHeight = 100
	RuleWidth    = 2

	TileY          = 326
	TileHeight     = 352
	TileGap        = 32
	TilePadding    = 30
	TileIconOffset = 28
	TileLabelLift  = 44
	TileAccent     = 112
	TileRadius     = 24
	FocusGap       = 7
	FocusWidth     = 7

	IconSize   = 72
	IconStroke = 6

	PanelY       = 232
	PanelWidth   = 920
	PanelPadding = 44
	PanelRadius  = 24
	PanelGap     = 24

	ListRowHeight  = 68
	ListRowPadding = 16
	ListRowRadius  = 12

	ClockFormat = "15:04"
)

var (
	Background   = color.RGBA{R: 13, G: 19, B: 31, A: 255}
	Surface      = color.RGBA{R: 24, G: 34, B: 51, A: 255}
	FocusSurface = color.RGBA{R: 33, G: 49, B: 67, A: 255}
	Border       = color.RGBA{R: 52, G: 68, B: 88, A: 255}
	Text         = color.RGBA{R: 246, G: 249, B: 253, A: 255}
	Secondary    = color.RGBA{R: 181, G: 198, B: 217, A: 255}
	Focus        = color.RGBA{R: 111, G: 226, B: 220, A: 255}

	FilmAccent     = color.RGBA{R: 174, G: 203, B: 251, A: 255}
	MusicAccent    = color.RGBA{R: 222, G: 184, B: 252, A: 255}
	GamesAccent    = color.RGBA{R: 173, G: 234, B: 198, A: 255}
	SettingsAccent = color.RGBA{R: 246, G: 213, B: 169, A: 255}

	FilmSurface     = color.RGBA{R: 36, G: 56, B: 82, A: 255}
	MusicSurface    = color.RGBA{R: 55, G: 43, B: 78, A: 255}
	GamesSurface    = color.RGBA{R: 32, G: 58, B: 56, A: 255}
	SettingsSurface = color.RGBA{R: 64, G: 53, B: 47, A: 255}
)
