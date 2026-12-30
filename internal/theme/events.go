package theme

import (
	"image/color"
	"time"
)

// Game events play on a pixel seascape. One canvas pixel covers EventScale
// screen pixels, so the scene ends at the shelf of cards.
const (
	EventCanvasWidth  = Width / EventScale
	EventCanvasHeight = 220
	EventScale        = 4
	EventFrame        = 80 * time.Millisecond
	EventStarTurns    = 4 // a star changes on every fourth frame
)

const (
	EventMetaY        = 190
	EventMetaTracking = 3
	EventTextWidth    = 848
	EventTitleLead    = 10
	EventDetailGap    = 79
	EventDetailLine   = 48
	EventNoteGap      = 68
	EventNoteInset    = 52
	EventNoteIcon     = 34
	EventActionGap    = 48
	EventActionHeight = 84
	EventActionPad    = 36
	EventActionIcon   = 26
	EventButtonRadius = 21
	EventLabelSize    = 30

	EventShelfY       = 750
	EventCards        = 3
	EventCardTop      = 787
	EventCardHeight   = 158
	EventCardGap      = 36
	EventCardWidth    = (Right - Left - (EventCards-1)*EventCardGap) / EventCards
	EventCardPad      = 28
	EventCardIcon     = 104
	EventCardTextLeft = 164
	EventCardLine     = 40
	EventCardLines    = 3
	EventCardRadius   = 21
	EventCardBorder   = 3
	EventChevron      = 12
)

// EventTitleSizes are tried in order. A size takes the given number of lines.
var EventTitleSizes = [...]struct{ Size, Line, Lines int }{
	{128, 0, 1}, {112, 0, 1}, {96, 0, 1}, {76, 84, 2}, {64, 74, 2}, {54, 64, 2}, {44, 54, 2},
}

const (
	EventDialogWidth   = 910 // for a short text, see EventDialogLayouts
	EventDialogPad     = 58
	EventDialogRadius  = 38
	EventDialogBorder  = 2
	EventDialogTitle   = 54
	EventDialogTitleH  = 82
	EventDialogMetaH   = 36
	EventDialogGap     = 18
	EventDialogBullet  = 10
	EventDialogIndent  = 30
	EventDialogButtonH = 84
	EventDialogRingGap = 6
	EventDialogRing    = 4
	EventWellHeight    = 188
	EventWellGlow      = 72 // percent of the ellipse until the edge colour
	EventSaveIcon      = 92
	EventGiftIcon      = 78
	EventRing          = 132
	EventStatusHeight  = 56
	EventStatusText    = 30
	EventBarHeight     = 14
	EventPercentWidth  = 110
)

// EventDialogLayouts are tried in order until the whole text fits.
var EventDialogLayouts = [...]struct{ Width, Text, Line int }{
	{EventDialogWidth, 30, 40}, {1320, 30, 40}, {Right - Left, 30, 40}, {Right - Left, MinText, 36},
}

// An applied event waits at the last early stage until the server confirms.
const (
	EventApplyFrame    = 40 * time.Millisecond
	EventCheckTime     = 450 * time.Millisecond
	EventAddTime       = 650 * time.Millisecond
	EventVerifyTime    = 550 * time.Millisecond
	EventDoneTime      = 450 * time.Millisecond
	EventDoneFill      = 200 * time.Millisecond
	EventStillStep     = 80 * time.Millisecond
	EventDropDelay     = 300 * time.Millisecond
	EventDropTime      = 900 * time.Millisecond
	EventRippleDelay   = 950 * time.Millisecond
	EventRippleTime    = 1150 * time.Millisecond
	EventCheckPercent  = 22
	EventAddPercent    = 61
	EventVerifyPercent = 87
)

// EventPalette colours one event. Sky runs from the top to the horizon, Sea
// from there to the bottom.
type EventPalette struct {
	Sky    [4]color.NRGBA
	Sea    [2]color.NRGBA
	Ridge  color.NRGBA
	Accent color.RGBA
	Mark   color.RGBA // details on the ticket, map or flute
}

var (
	EventMystic = EventPalette{
		Sky: [4]color.NRGBA{hex(0x07142e), hex(0x194679), hex(0x4291a4), hex(0xffc996)},
		Sea: [2]color.NRGBA{hex(0x285e7f), hex(0x0a1c39)}, Ridge: hex(0xffc994),
		Accent: color.RGBA(hex(0x77f4cf)), Mark: color.RGBA(hex(0x142442)),
	}
	EventAurora = EventPalette{
		Sky: [4]color.NRGBA{hex(0x190f3d), hex(0x52357d), hex(0xb55891), hex(0xffc599)},
		Sea: [2]color.NRGBA{hex(0x7e4575), hex(0x180f35)}, Ridge: hex(0xfa9baf),
		Accent: color.RGBA(hex(0xefb0fe)), Mark: color.RGBA(hex(0x142442)),
	}
	EventSeaMap = EventPalette{
		Sky: [4]color.NRGBA{hex(0x102849), hex(0x2e716f), hex(0xef996f), hex(0xffde82)},
		Sea: [2]color.NRGBA{hex(0x367377), hex(0x082238)}, Ridge: hex(0xffcb86),
		Accent: color.RGBA(hex(0xffd396)), Mark: color.RGBA(hex(0x905a35)),
	}
	// EventAzure also serves every event without a scene of its own.
	EventAzure = EventPalette{
		Sky: [4]color.NRGBA{hex(0x0a1033), hex(0x263f8c), hex(0x6f93d8), hex(0xf6e3c4)},
		Sea: [2]color.NRGBA{hex(0x3a5ca3), hex(0x0a1738)}, Ridge: hex(0xf6e3c4),
		Accent: color.RGBA(hex(0xa3c8ff)), Mark: color.RGBA(hex(0x142442)),
	}
)

var (
	EventInk         = color.RGBA(hex(0x071020))
	EventMuted       = color.RGBA(hex(0xc0cde0))
	EventNote        = color.RGBA(hex(0xe3edff))
	EventCard        = color.RGBA(hex(0x131e36))
	EventCardEdge    = color.RGBA(hex(0x2f3f58))
	EventCardChosen  = color.RGBA(hex(0x193644))
	EventBackdrop    = color.NRGBA{R: 2, G: 8, B: 21, A: 204}
	EventDialog      = color.RGBA(hex(0x101d34))
	EventDialogEdge  = color.RGBA(hex(0x3d485b))
	EventDialogPanel = color.RGBA(hex(0x0a1529))
	EventWell        = color.RGBA(hex(0x0b162b))
	EventBarTrack    = color.RGBA(hex(0x3a4559))
	EventGlowMix     = uint8(72) // how much accent the middle of the well takes

	EventStar        = alpha(0xe1ffff, 0x80)
	EventBrightStar  = hex(0xffffff)
	EventMoon        = hex(0xfff5ce)
	EventMoonHalo    = alpha(0xffeba2, 0x0a)
	EventCloud       = alpha(0xffecdb, 0x20)
	EventFarHills    = alpha(0x59628c, 0x88)
	EventNearHills   = hex(0x334770)
	EventRock        = hex(0x132442)
	EventRockLight   = hex(0x285074)
	EventRockSpray   = hex(0x6291a0)
	EventRockEdge    = hex(0x6597a6)
	EventRockGreen   = hex(0x28705c)
	EventSeaLight    = alpha(0x86f9ec, 0x32)
	EventMoonPath    = alpha(0xffe0a8, 0x71)
	EventGlint       = hex(0x84d9ed)
	EventMoonGlint   = hex(0xffebc5)
	EventTwinkle     = hex(0xfffbcc)
	EventVeilBottom  = 0.32
	EventVeilTop     = 0.23
	EventVeilTopDark = 0.6
)

// EventVeil darkens the scene behind the text, from left to right.
var EventVeil = [...]struct{ At, Dark float64 }{{0.01, 1}, {0.20, 0.933}, {0.43, 0.788}, {0.66, 0}}

func hex(rgb uint32) color.NRGBA { return alpha(rgb, 255) }

func alpha(rgb uint32, a uint8) color.NRGBA {
	return color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: a}
}
