package theme

import (
	"image/color"
	"time"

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

	HomeTitleSize     = 102
	HomeTitleBaseline = 470
	SceneLeft         = 730
	SceneTop          = 160
	SceneRight        = Width - SafeX
	SceneBottom       = 828
	PlaqueDepth       = 32
	OrbitDuration     = 180 * time.Millisecond
	OrbitFrameTime    = 45 * time.Millisecond

	ClockWidth  = 150
	ClockHeight = 66

	NavigationY      = 880
	NavigationHeight = 110
	NavigationGap    = 34
	NavigationRadius = 24
	TileLabelSize    = 36
	TileIconGap      = 16
	IconSize         = 42
	IconStroke       = 4

	PanelY       = 320
	PanelWidth   = 920
	PanelPadding = 44
	PanelGap     = 24

	ListRowHeight  = 68
	ListRowPadding = 16
	ListRowRadius  = 12
	ListFocusWidth = 7

	ClockFormat = "15:04"
)

var (
	FocusSurface = color.RGBA{R: 33, G: 49, B: 67, A: 255}
	Text         = color.RGBA{R: 246, G: 249, B: 253, A: 255}
	Focus        = color.RGBA{R: 111, G: 226, B: 220, A: 255}
	Navigation   = color.RGBA{R: 10, G: 22, B: 32, A: 255}
	Selected     = color.RGBA{R: 213, G: 249, B: 244, A: 255}
	SelectedInk  = color.RGBA{R: 12, G: 36, B: 42, A: 255}
	IceLight     = color.RGBA{R: 217, G: 248, B: 250, A: 255}
	IceDark      = color.RGBA{R: 66, G: 116, B: 147, A: 255}
	IceSeam      = color.RGBA{R: 56, G: 104, B: 132, A: 255}
	SnowLight    = color.RGBA{R: 185, G: 231, B: 240, A: 255}
	SnowDark     = color.RGBA{R: 106, G: 162, B: 188, A: 255}
	FloeDark     = color.RGBA{R: 28, G: 57, B: 89, A: 255}
	TunnelLight  = color.RGBA{R: 252, G: 199, B: 115, A: 255}
	TunnelDark   = color.RGBA{R: 94, G: 60, B: 64, A: 255}
	PanelEdge    = color.RGBA{R: 43, G: 78, B: 99, A: 255}
	PanelLit     = color.RGBA{R: 113, G: 177, B: 191, A: 255}
)
