package theme

import (
	"image/color"
	"time"
)

// The games pages share the canvas, the veil and the frame time of the events.
const (
	GameHistoryWait  = time.Second            // the consoles wait this long for the recent games
	GameLoadingAfter = 300 * time.Millisecond // a shorter load does not say so
	GameRest         = 60 * time.Millisecond  // a selection rests before its scene follows
	GameChange       = 320 * time.Millisecond // from the old scene to the new one
	GameChangeFrame  = 40 * time.Millisecond  // a tick while a scene waits or changes
	GameMoreRows     = 3                      // this close to the end a list loads its next part
	GameEmptyPages   = 5                      // in a row, before a list asks what to do
	GameSkips        = 2                      // ticks in a row that waiting keys may take
	GameAhead        = 2                      // scenes painted ahead on each side of the selection
	GameStillAt      = 4 * time.Second        // where the movement stands when animation is off
	GameStills       = 24                     // 0.4 MB each
	GameRegions      = 8                      // the web display sends full frames above this
	GameTickArea     = EventCanvasWidth * EventCanvasHeight / 32

	// A change of scene lands in short runs of tiles, right of the text.
	GameTile       = 16
	GameRunMin     = 2
	GameRunMax     = 4
	GameTileSpread = 96
	GameMoverJump  = 8    // a part that moves further leaves its old place first
	GameSunLight   = 0.86 // the disc is toned down for the OLED

	// Milliseconds for one canvas pixel, and for one position of the wings.
	GameHeronStep = 140
	GameHeronWing = 280
	GameTrainStep = 60

	// Radians a millisecond, for the lanterns in the wind and their light.
	GameLanternSway = .0011
	GameLanternGlow = .0017

	// Radians a millisecond, for the layers of the paper theatre.
	GameSwellSlide = .0002

	// The text ends at GameTextEnd. A grid page lifts the scene and ends it
	// above the tiles.
	GameTextEnd   = 236
	GameChangeTop = 31
	GameChangeEnd = 171
	GameGridLift  = 30
	GameGridEnd   = 116
	GameGridFade  = 30
	// On a grid page the moon, clouds, balloons and the highest peak stay below the
	// date and the clock.
	GameGridSun   = 84
	GameGridDrop  = 26
	GameGridPeak  = 92
	GameGridCloud = 64
)

// The start page of Games. What it shares with the events has their sizes.
const (
	GameTileSize      = 216
	GameTilesShown    = 7
	GameTilePitch     = (Right - Left - GameTileSize) / (GameTilesShown - 1)
	GameTileTop       = 764
	GameTileRadius    = 14
	GameRing          = 6
	GameRingRest      = 2 // while the header has the keys
	GameRingGap       = 4
	GameRecentShelfY  = 738 // baseline of the heading above the tiles
	GameTileIcon      = 44
	GameTilePad       = 20
	GameTileLine      = 36
	GameTileNameTop   = 98 // first line of a name under the icon
	GameTileLongTop   = 62 // and of a name that needs the room of the icon
	GameTileLines     = 4
	GameTileLabel     = 50 // height of the strip that names the save
	GameTileLabelIcon = 28
	GameTileLabelPad  = 14
	GameTileLabelLeft = 52
	GameTiles         = 56  // kept in memory, 0.5 MB each
	GameReach         = 10  // tiles on each side of the selection in a row that get their art
	GameRowsReach     = 2   // rows above and below a grid that get it too
	GameTileDim       = 189 // of 256, the light of a tile without the focus

	GameHeroBottom  = 688
	GameNameSmall   = 44 // of a console name that needs two lines
	GameNameLine    = 52
	GameNameDrop    = 10 // clear of the count above, and of the line below
	GameTitleLines  = 3  // of a name that is too long for every size
	GameDetailTight = 70 // under a title of two lines
	GameNoteGap     = 66
	GamePillHeight  = 50
	GamePillLift    = 36 // from the baseline of the heading to the top
	GamePillPad     = 22
	GamePillIcon    = 18
	GamePillLabel   = 12 // between the arrow and the name
	GamePillGap     = 16
	GameArrowsWidth = 84
	GameArrowsInset = 6

	GameCardTint     = 0.17 // how much accent a focused card takes
	GameCardRest     = 0.08 // the same while the header has the keys
	GameTileTint     = 0.1
	GameTileIconRest = 0.75
)

// The list of a console and the search.
const (
	GameGridTop     = 496 // where the posters of films start
	GameGridPitch   = 260
	GameGridRows    = 2
	GameGridBottom  = GameGridTop + (GameGridRows-1)*GameGridPitch + GameTileSize
	GameGridNote    = 52 // from the title to a notice
	GameScrollLeft  = Right + 22
	GameScrollWidth = 6
	GameScrollThumb = 60

	GameFieldTop    = 212
	GameFieldHeight = 68
	GameFieldPad    = 22
	GameFieldText   = 34
	GameFieldRadius = 16
	GameFieldEdge   = 2
	GameCaretWidth  = 4
	GameCaretHeight = 36
	GameKeyTop      = 300
	GameKeyText     = 30
	GameKeyTint     = 0.24
	GameStatusY     = 798
	GameStatusLine  = 52
)

// ListMetaY is the accent line above the title of a list, here and in Films and
// series. It is higher than on other pages, to leave room for the titles.
const ListMetaY = 178

// GameListTitles leave room for the two rows of tiles.
var GameListTitles = []TitleFit{{96, 0, 1}, {76, 84, 2}, {64, 74, 2}, {54, 62, 3}, {44, 52, 3}}

const (
	GameIconTilt   = -12 // degrees
	GameArtChroma  = 0.13
	GameArtLight   = 0.105
	GameArtSpread  = 0.45 // of the distance between the hues of a scene
	GameArtMud     = 0.2  // how much dark yellow loses
	GameArtCalm    = 0.3  // how much dark red and dark green lose
	GameArtAccent  = 0.86 // lightness of an accent from box art
	GameAccentLow  = 0.085
	GameAccentHigh = 0.115
)

// The slots of a palette. The last ones mean something else in each scene.
const (
	GameAccent = iota
	GameSkyTop
	GameSkyHigh
	GameSkyLow
	GameSkyEdge
	GameSun
	GameFar
	GameNear
	GameDark
	GameMid
	GameLit
	GameGround
	GameDepth
	GameOwn
	GameInks = GameOwn + 8
)

// GamePalette holds every colour of one scene that box art may change.
type GamePalette [GameInks]color.NRGBA

// GameScene is a palette with the slots that box art looks at. Main and Second
// are the references for its two hues. Slots in Light follow the second hue.
type GameScene struct {
	Inks         GamePalette
	Main, Second int
	Light        uint32
}

func slots(list ...int) (set uint32) {
	for _, slot := range list {
		set |= 1 << slot
	}
	return set
}

var (
	GameWindmill = GameScene{Main: GameSkyHigh, Second: GameSkyEdge, Light: slots(GameAccent, GameSkyEdge),
		Inks: GamePalette{GameAccent: hex(0xcfe88a), GameSkyTop: hex(0x0a1c17), GameSkyHigh: hex(0x1f4d38), GameSkyLow: hex(0x6c9a4c), GameSkyEdge: hex(0xd3e58c)}}
	// Own slots: glow, then three balloon colours.
	GameCanyon = GameScene{Main: GameSkyHigh, Second: GameOwn, Light: slots(GameAccent, GameSkyEdge, GameOwn, GameSun, GameLit, GameOwn+1),
		Inks: GamePalette{GameAccent: hex(0xffc48f), GameSkyTop: hex(0x170e38), GameSkyHigh: hex(0x46307c), GameSkyLow: hex(0xb24f86), GameSkyEdge: hex(0xffb98a),
			GameSun: hex(0xffe9bd), GameFar: hex(0x7a4a86), GameNear: hex(0x4a2c62), GameDark: hex(0x2a1742), GameMid: hex(0x6b3a63), GameLit: hex(0xf59a72),
			GameGround: hex(0x6d3a5c), GameDepth: hex(0x170d2c), GameOwn: hex(0xffd9a6), GameOwn + 1: hex(0xffc45e), GameOwn + 2: hex(0xe4577c), GameOwn + 3: hex(0x54c6c4)}}
	// Own slots: snow, falling water, two greens of the pines.
	GameWaterfall = GameScene{Main: GameSkyHigh, Second: GameSun, Light: slots(GameAccent, GameSkyEdge, GameSun, GameLit),
		Inks: GamePalette{GameAccent: hex(0xa9c6ff), GameSkyTop: hex(0x0a1138), GameSkyHigh: hex(0x27418c), GameSkyLow: hex(0x5a7fc4), GameSkyEdge: hex(0xf3cfc0),
			GameSun: hex(0xfff1d0), GameFar: hex(0x4d64a4), GameDark: hex(0x101c3c), GameMid: hex(0x253c70), GameLit: hex(0x93b4d8),
			GameGround: hex(0x2d5a93), GameDepth: hex(0x0a1734), GameOwn: hex(0xa9bfe6), GameOwn + 1: hex(0xcfe6ff), GameOwn + 2: hex(0x0f2f3c), GameOwn + 3: hex(0x1f5a58)}}
	// Own slots: four faces of rock, two of snow, the cabin.
	GamePeaks = GameScene{Main: GameSkyHigh, Second: GameSun, Light: slots(GameAccent, GameSkyEdge, GameSun, GameLit),
		Inks: GamePalette{GameAccent: hex(0xffb99a), GameSkyTop: hex(0x081530), GameSkyHigh: hex(0x1b4a72), GameSkyLow: hex(0x4f94a8), GameSkyEdge: hex(0xf7c9b0),
			GameSun: hex(0xffe6c4), GameLit: hex(0xffc7a4), GameGround: hex(0x3f7c98), GameDepth: hex(0x0a1b38),
			GameOwn: hex(0x142a4c), GameOwn + 1: hex(0x21456f), GameOwn + 2: hex(0x3a6b94), GameOwn + 3: hex(0x79a9c2),
			GameOwn + 4: hex(0x8fb4d2), GameOwn + 5: hex(0xe6f3fb), GameOwn + 6: hex(0x2a1c2e)}}
	// Own slots: three faces of a cool cube, three of a warm one, a lit window.
	GameHarbour = GameScene{Main: GameSkyHigh, Second: GameSkyEdge, Light: slots(GameAccent, GameSkyEdge, GameSun, GameLit, GameOwn+6),
		Inks: GamePalette{GameAccent: hex(0xc3b2ff), GameSkyTop: hex(0x150f36), GameSkyHigh: hex(0x3d2f7a), GameSkyLow: hex(0x8d55a0), GameSkyEdge: hex(0xff9f7d),
			GameSun: hex(0xffdcb0), GameFar: hex(0x4b3a7c), GameDark: hex(0x1c1540), GameLit: hex(0xffb48e), GameGround: hex(0x4a3a80), GameDepth: hex(0x100c2c),
			GameOwn: hex(0x8f86d6), GameOwn + 1: hex(0x5a4fa6), GameOwn + 2: hex(0x352c6e), GameOwn + 3: hex(0xe0a7b8), GameOwn + 4: hex(0xa5628f), GameOwn + 5: hex(0x5b3568),
			GameOwn + 6: hex(0xffd27d)}}
	// Dark, mid and lit are the stone. Own slots: trunk, three of blossom, lamp.
	GameBridge = GameScene{Main: GameSkyHigh, Second: GameOwn + 1, Light: slots(GameAccent, GameSkyEdge, GameOwn+1, GameOwn+2, GameOwn+4, GameSun),
		Inks: GamePalette{GameAccent: hex(0xffb3c9), GameSkyTop: hex(0x0a1f33), GameSkyHigh: hex(0x1c5468), GameSkyLow: hex(0x5f9c9c), GameSkyEdge: hex(0xffd0c0),
			GameSun: hex(0xfff0d6), GameFar: hex(0x3a7280), GameNear: hex(0x235462), GameDark: hex(0x14303f), GameMid: hex(0x2b5566), GameLit: hex(0x6d9da0),
			GameGround: hex(0x123f52), GameOwn: hex(0x1b2030), GameOwn + 1: hex(0xf59cb8), GameOwn + 2: hex(0xb7557f), GameOwn + 3: hex(0x6b2f5c), GameOwn + 4: hex(0xffd98a)}}
	// Dark, mid and lit are the banks. Own slots: water in the sun, water in the
	// shade, two of the trees, the hut, the herons.
	GameTerraces = GameScene{Main: GameSkyHigh, Second: GameSkyEdge, Light: slots(GameAccent, GameSkyEdge, GameSun, GameLit, GameOwn, GameOwn+5),
		Inks: GamePalette{GameAccent: hex(0xffdc62), GameSkyTop: hex(0x1a120f), GameSkyHigh: hex(0x6b3f12), GameSkyLow: hex(0xd18a2a), GameSkyEdge: hex(0xffe19a),
			GameSun: hex(0xfff3cc), GameFar: hex(0x9a6a2c), GameNear: hex(0x5d5a2c), GameDark: hex(0x10261c), GameMid: hex(0x2a5a34), GameLit: hex(0xc3cc5a),
			GameGround: hex(0x3a4a26), GameDepth: hex(0x0c1a14), GameOwn: hex(0xffd98a), GameOwn + 1: hex(0x2b5560), GameOwn + 2: hex(0x17392a), GameOwn + 3: hex(0x3f7238), GameOwn + 4: hex(0x4a2a18), GameOwn + 5: hex(0xfff8e6)}}
	// Dark, mid and lit are the houses. Own slots: lit windows, the odd cool
	// one, the train, its stripe, the lights on the masts.
	GameSkyline = GameScene{Main: GameSkyHigh, Second: GameOwn, Light: slots(GameAccent, GameSkyEdge, GameSun, GameLit, GameOwn, GameOwn+3, GameOwn+4),
		Inks: GamePalette{GameAccent: hex(0xff9a92), GameSkyTop: hex(0x15061a), GameSkyHigh: hex(0x4d0f33), GameSkyLow: hex(0xa3213f), GameSkyEdge: hex(0xf2664c),
			GameSun: hex(0xffe6cc), GameFar: hex(0x7a1a3c), GameNear: hex(0x40102f), GameDark: hex(0x1c0820), GameMid: hex(0x6a1f40), GameLit: hex(0xff8a70),
			GameGround: hex(0x4d1233), GameDepth: hex(0x12061a), GameOwn: hex(0xffd27a), GameOwn + 1: hex(0x6fd6cc), GameOwn + 2: hex(0x2f7680), GameOwn + 3: hex(0xf0dcc8), GameOwn + 4: hex(0xff5a4a)}}
	// Dark, mid and lit are the poles, the steps and the edge of the roofs. Own
	// slots: a lit shop, a paper lantern, its light, the cloths, wood, roof tiles,
	// wet stones, the gate.
	GameLanterns = GameScene{Main: GameSkyHigh, Second: GameOwn, Light: slots(GameAccent, GameSun, GameOwn, GameOwn+1, GameOwn+2, GameOwn+7),
		Inks: GamePalette{GameAccent: hex(0xffcb3d), GameSkyTop: hex(0x0a1420), GameSkyHigh: hex(0x1d3a4c), GameSkyLow: hex(0x4d6a74), GameSkyEdge: hex(0xd9a98a),
			GameSun: hex(0xfff0d2), GameFar: hex(0x2b4350), GameNear: hex(0x4a3434), GameDark: hex(0x15141c), GameMid: hex(0x4f4a4c), GameLit: hex(0x8fa3a6),
			GameGround: hex(0x1c2830), GameDepth: hex(0x0d141c), GameOwn: hex(0xffc874), GameOwn + 1: hex(0xe2482c), GameOwn + 2: hex(0xff9d45), GameOwn + 3: hex(0x24506a), GameOwn + 4: hex(0x59301f), GameOwn + 5: hex(0x24303c), GameOwn + 6: hex(0x2c3038), GameOwn + 7: hex(0xc23a24)}}
	// Dark, mid and lit are the curtains, far and near two hills. Own slots: four
	// layers of the sea from back to front, white paper, its folded side, gold.
	GameTheatre = GameScene{Main: GameSkyHigh, Second: GameMid, Light: slots(GameSkyEdge, GameSun, GameDark, GameMid, GameLit, GameOwn+4, GameOwn+5, GameOwn+6),
		Inks: GamePalette{GameAccent: hex(0x7cf0dc), GameSkyTop: hex(0x08222c), GameSkyHigh: hex(0x1c6a70), GameSkyLow: hex(0x6cc0aa), GameSkyEdge: hex(0xf3e0a8),
			GameSun: hex(0xfff6dc), GameFar: hex(0x52a596), GameNear: hex(0x2f8080), GameDark: hex(0x2c0b18), GameMid: hex(0xa8303c), GameLit: hex(0xf0705c),
			GameGround: hex(0x3a2230), GameDepth: hex(0x140c16), GameOwn: hex(0x58b4b0), GameOwn + 1: hex(0x35919a), GameOwn + 2: hex(0x1f6a7c), GameOwn + 3: hex(0x12465c), GameOwn + 4: hex(0xfdf3e0), GameOwn + 5: hex(0xd9b8a0), GameOwn + 6: hex(0xe6b25a)}}
	// Dark, mid and lit are the pines and the snow. Own slots: two colours of
	// the northern lights, shaded snow, brick, two of the warm door.
	GameIgloo = GameScene{Main: GameSkyHigh, Second: GameOwn + 4, Light: slots(GameAccent, GameOwn+4, GameOwn+5),
		Inks: GamePalette{GameAccent: hex(0xa9dcff), GameSkyTop: hex(0x060f28), GameSkyHigh: hex(0x0f2f58), GameSkyLow: hex(0x1d5b7c), GameSkyEdge: hex(0x7fb8c0),
			GameFar: hex(0x1c3f63), GameDark: hex(0x0a1c38), GameMid: hex(0x3d6d92), GameLit: hex(0xa8d3e6), GameDepth: hex(0x0a1c38),
			GameOwn: hex(0x5ff0c0), GameOwn + 1: hex(0x4fa8e8), GameOwn + 2: hex(0x1b3a5c), GameOwn + 3: hex(0x274f74), GameOwn + 4: hex(0xffc98a), GameOwn + 5: hex(0xf08a4b)}}
	// Dark and mid are the wolf and the trees, lit is moonlight on an edge. Own
	// slots: mist, two of rock, the ring around the moon, lit windows.
	GameRidge = GameScene{Main: GameSkyHigh, Second: GameSun, Light: slots(GameAccent, GameSun, GameOwn+4),
		Inks: GamePalette{GameAccent: hex(0xd9c8ff), GameSkyTop: hex(0x080d2a), GameSkyHigh: hex(0x1b2560), GameSkyLow: hex(0x41408c), GameSkyEdge: hex(0xa878a6),
			GameSun: hex(0xf6e3bd), GameFar: hex(0x4a4a8c), GameNear: hex(0x33396f), GameDark: hex(0x0a1233), GameMid: hex(0x111b45), GameLit: hex(0xc8b4e0),
			GameGround: hex(0x070f26), GameDepth: hex(0x070f26), GameOwn: hex(0x8f8ec4), GameOwn + 1: hex(0x1a2350), GameOwn + 2: hex(0x2f3b78), GameOwn + 3: hex(0xd9b8e8), GameOwn + 4: hex(0xffc37a)}}
)

// GameVeil is the EventVeil with more shade where a line of text ends, since
// some of these scenes are lighter there than the sea.
var GameVeil = [...]struct{ At, Dark float64 }{{0.01, 1}, {0.20, 0.933}, {0.43, 0.788}, {0.49, 0.67}, {0.66, 0}}

// These stay the same with every box art.
var (
	GameStar     = hex(0xe1ffff)
	GameTwinkle  = hex(0xfffbcc)
	GameWhite    = hex(0xffffff)
	GameLamp     = hex(0xffce7a)
	GameDoorGlow = hex(0xfff0c8)
	GameTileBack = color.RGBA(hex(0x0b1428)) // behind box art and the name of a save
	GameIconMark = color.RGBA(hex(0x142442))
)
