package theme

import (
	"image/color"
	"time"
)

const (
	OLEDDeepDelay    = 5 * time.Minute
	OLEDMoveInterval = 30 * time.Second
	OLEDMarkWidth    = 84
	OLEDMarkHeight   = OLEDMarkWidth / 2
)

var (
	OLEDBlack = color.RGBA{0, 0, 0, 255}
	OLEDMark  = color.RGBA{24, 24, 24, 255}
)
