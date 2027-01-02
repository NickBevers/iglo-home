package theme

import "time"

// HomeRestFrame is how often the home screen looks whether its scene can move
// again, while OLED care covers it.
const HomeRestFrame = time.Second

// The home screen. It shares the canvas and the text column of the Games pages.
const (
	HomeIconSize = 52
	HomeIconGap  = 16

	HomeButtonTop    = 150
	HomeButtonHeight = 50
	HomeButtonPad    = 23
	HomeButtonGap    = 16
	HomeButtonRadius = 25
	HomeNowGap       = 12  // between the state and the title
	HomeNowWidth     = 560 // of the button that opens the player

	HomeMetaY    = 286
	HomeTitleY   = 382
	HomeDetailY  = 446
	HomeActionY  = 492
	HomeHeadingY = 678

	HomeTileTop      = 712
	HomeTileGap      = 27
	HomeTileWidth    = (Right - Left - (DashboardTiles-1)*HomeTileGap) / DashboardTiles
	HomeTileHeight   = HomeTileWidth * 9 / 16
	HomeTileRadius   = 14
	HomeTileName     = 46 // baselines under the art
	HomeTileDetail   = 82
	HomeTileBottom   = HomeTileTop + HomeTileHeight + 90 // above a notice
	HomeHolderLine   = 36
	HomeBarInset     = 14
	HomeBarHeight    = 8
	HomeBarBottom    = 12
	HomeCardInset    = 36
	HomeCardTitle    = 78
	HomeCardDetail   = 128
	HomeActionWidth  = 318
	HomeActionHeight = 70
)

// HomeTitles end on the same baseline. Two lines stay clear of the line above.
var HomeTitles = []TitleFit{{84, 0, 1}, {76, 0, 1}, {64, 0, 1}, {54, 0, 1}, {44, 52, 2}}
