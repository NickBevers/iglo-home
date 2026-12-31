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
	EventHoldSteps    = 8 // repeats of a TV remote until a held arrow goes faster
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

	EventTabHeight = 44
	EventTabPad    = 20
	EventTabGap    = 12
	EventTabCount  = 10 // between the name and the number
)

// TitleFit takes at most the given number of lines.
type TitleFit struct{ Size, Line, Lines int }

// EventTitleSizes are tried in order.
var EventTitleSizes = []TitleFit{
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

// The meadow of the event Pokémon and the cottage of the eggs. Sea is the grass
// here, from the hills to the front.
var (
	EventDusk = EventPalette{
		Sky: [4]color.NRGBA{hex(0x14143a), hex(0x433a78), hex(0xa9699a), hex(0xffc38c)},
		Sea: [2]color.NRGBA{hex(0x3f5a58), hex(0x0c1c26)}, Ridge: hex(0xffc793),
		Accent: color.RGBA(hex(0xffd08a)), Mark: color.RGBA(hex(0x33244a)),
	}
	EventForest = EventPalette{
		Sky: [4]color.NRGBA{hex(0x06211f), hex(0x1c5a4b), hex(0x6fae7d), hex(0xf0e3a0)},
		Sea: [2]color.NRGBA{hex(0x2c6b4a), hex(0x06201c)}, Ridge: hex(0xe6eba0),
		Accent: color.RGBA(hex(0xa6efa0)), Mark: color.RGBA(hex(0x123528)),
	}
	EventStarry = EventPalette{
		Sky: [4]color.NRGBA{hex(0x050a26), hex(0x142a63), hex(0x3a5a9c), hex(0xa9b8dc)},
		Sea: [2]color.NRGBA{hex(0x2b4668), hex(0x07122a)}, Ridge: hex(0xd8e2ff),
		Accent: color.RGBA(hex(0xffe58a)), Mark: color.RGBA(hex(0x1c2850)),
	}
	EventRibbons = EventPalette{
		Sky: [4]color.NRGBA{hex(0x061528), hex(0x12395a), hex(0x2f6f82), hex(0xa8d8c4)},
		Sea: [2]color.NRGBA{hex(0x22525a), hex(0x061826)}, Ridge: hex(0xb8f4dc),
		Accent: color.RGBA(hex(0x86f2d4)), Mark: color.RGBA(hex(0x10304a)),
	}
	EventLake = EventPalette{
		Sky: [4]color.NRGBA{hex(0x071a3c), hex(0x1c528c), hex(0x5aa6cc), hex(0xe4ecd2)},
		Sea: [2]color.NRGBA{hex(0x2a6286), hex(0x07203a)}, Ridge: hex(0xd8f2f4),
		Accent: color.RGBA(hex(0x8edcff)), Mark: color.RGBA(hex(0x103050)),
	}
	EventSunset = EventPalette{
		Sky: [4]color.NRGBA{hex(0x2b1030), hex(0x823648), hex(0xe07a4a), hex(0xffd37a)},
		Sea: [2]color.NRGBA{hex(0x6e4a3c), hex(0x201220)}, Ridge: hex(0xffc06a),
		Accent: color.RGBA(hex(0xffbb8a)), Mark: color.RGBA(hex(0x4a1c24)),
	}
	EventPink = EventPalette{
		Sky: [4]color.NRGBA{hex(0x25123f), hex(0x74428a), hex(0xd98ab8), hex(0xffd6cf)},
		Sea: [2]color.NRGBA{hex(0x6a5480), hex(0x1a1234)}, Ridge: hex(0xffcfe2),
		Accent: color.RGBA(hex(0xffb6dc)), Mark: color.RGBA(hex(0x4a2050)),
	}
	EventCottage = EventPalette{
		Sky: [4]color.NRGBA{hex(0x1a1433), hex(0x4a3560), hex(0x9c6274), hex(0xf2b888)},
		Sea: [2]color.NRGBA{hex(0x4c5146), hex(0x14181f)}, Ridge: hex(0xf6c08e),
		Accent: color.RGBA(hex(0xffdca0)), Mark: color.RGBA(hex(0x8a5236)),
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
	EventFirefly     = hex(0xffefa0)
	EventRibbonGreen = alpha(0x7dffc8, 0x34)
	EventRibbonPink  = alpha(0xe59cff, 0x2a)
	EventWall        = hex(0x5b4048)
	EventWallShade   = hex(0x46313f)
	EventRoof        = hex(0x2c2036)
	EventLamp        = hex(0xffd98a)
	EventLampGlow    = alpha(0xffc870, 0x16)
	EventStraw       = hex(0xc4935a)
	EventStrawShade  = hex(0x6e4a34)
	EventShell       = hex(0xfff1d8)
	EventShellSpot   = hex(0xe0a070)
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
