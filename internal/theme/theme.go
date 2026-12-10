package theme

import (
	"image/color"

	"github.com/NickBevers/iglo-home/internal/display"
)

const (
	Width  = display.Width
	Height = display.Height
	SafeY  = Height / 20

	ColumnWidth = 760
	ColumnLeft  = (Width - ColumnWidth) / 2
	ColumnRight = ColumnLeft + ColumnWidth

	HeaderY        = 176
	HeaderBaseline = 246
	TitleSize      = 72
	ClockSize      = 32
	ClockWidth     = 130

	MenuY            = 352
	MenuRowHeight    = 110
	MenuLabelSize    = 48
	MenuPadding      = 32
	MenuRadius       = 12
	MenuDivider      = 2
	MenuMarkerWidth  = 5
	MenuMarkerHeight = 42

	BodySize       = 36
	ListRowHeight  = 80
	ListRowPadding = 32
	ListRowRadius  = 12
	ListFocusWidth = 5

	ClockFormat = "15:04"
)

var (
	Background   = color.RGBA{R: 18, G: 20, B: 23, A: 255}
	FocusSurface = color.RGBA{R: 35, G: 41, B: 49, A: 255}
	Divider      = color.RGBA{R: 48, G: 53, B: 61, A: 255}
	Text         = color.RGBA{R: 245, G: 247, B: 250, A: 255}
	Secondary    = color.RGBA{R: 192, G: 200, B: 211, A: 255}
	Focus        = color.RGBA{R: 173, G: 216, B: 244, A: 255}
)
