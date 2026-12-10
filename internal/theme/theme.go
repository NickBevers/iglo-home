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

	HomeTitleSize     = 112
	HomeTitleBaseline = 548

	ClockWidth  = 150
	ClockHeight = 66

	NavigationY      = 848
	NavigationHeight = 124
	NavigationRadius = 24
	NavigationInset  = 10
	NavigationBorder = 2
	TileRadius       = 16
	TileLabelSize    = 36
	TileIconGap      = 16
	IconSize         = 42
	IconStroke       = 4

	PanelY       = 320
	PanelWidth   = 920
	PanelPadding = 44
	PanelRadius  = 24
	PanelGap     = 24

	ListRowHeight  = 68
	ListRowPadding = 16
	ListRowRadius  = 12
	ListFocusWidth = 7

	ClockFormat = "15:04"
)

var (
	Surface      = color.RGBA{R: 24, G: 34, B: 51, A: 255}
	FocusSurface = color.RGBA{R: 33, G: 49, B: 67, A: 255}
	Border       = color.RGBA{R: 52, G: 68, B: 88, A: 255}
	Text         = color.RGBA{R: 246, G: 249, B: 253, A: 255}
	Focus        = color.RGBA{R: 111, G: 226, B: 220, A: 255}
	Navigation   = color.RGBA{R: 10, G: 22, B: 32, A: 255}
	Selected     = color.RGBA{R: 213, G: 249, B: 244, A: 255}
	SelectedInk  = color.RGBA{R: 12, G: 36, B: 42, A: 255}
)
