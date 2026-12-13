package theme

import "image/color"

const (
	MusicPairQRSize       = 576
	MusicPairQuietModules = 4
	MusicPairQRTop        = 184
	MusicPairInstructionY = 145
	MusicPairAddressY     = 807
	MusicPairFingerprintY = 858
	MusicPairStatusY      = 925
	MusicPairStatusWidth  = 144
	MusicPairStatusGap    = 12
	MusicPairStatusHeight = 54
	MusicPairMessageWidth = 1000
	MusicPairActionWidth  = 310
	MusicPairActionHeight = 60
	MusicPairActionTop    = 959
)

var (
	MusicPairQRLight = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	MusicPairQRDark  = color.RGBA{A: 255}
)
