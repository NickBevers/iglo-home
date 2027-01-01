package theme

import (
	"image/color"
	"time"
)

// A start changes its words when the service takes longer.
const (
	GameStartStep = 60 * time.Millisecond
	GameStartWait = 1500 * time.Millisecond
	GameStartSlow = 6 * time.Second
)

// EventDialogTitleLine is from one line of a long question to the next.
const EventDialogTitleLine = 66

// The page of one game and its lists. What it shares with the events and the
// start page of Games has their sizes.
const (
	GamePageColumns = 3
	GamePageCards   = 601 // top of the first of two rows
	GamePageRow     = 186 // from one row of cards to the next

	GamePageArt       = GameTileSize // the box art of the start page needs no new scaling
	GamePageArtTop    = 300
	GamePageArtRadius = GameTileRadius
	GamePageArtRing   = 6 // dark, between the art and the scene

	GamePageDetailGap  = 79
	GamePageDetailPair = 70 // under a title of two or three lines
	GamePageNoteGap    = 66
	GamePageNoticeLine = 40
	GamePageHeadGap    = 40 // between the name in the header and the date

	GameVersionButton = 40 // from the title to the button with its version
	GameVersionNote   = 154
	GameVersionRoom   = 560 // for the name of a version

	GameStartSteps = 4    // in which the other cards leave the one that starts
	GameCardHeld   = 0.45 // of the accent, on the edge of a card that needs no key

	GameProblemGap      = 78 // from the title to why the game did not start
	GameProblemSize     = 42
	GameProblemLead     = 50
	GameProblemText     = 54
	GameProblemTextSize = 32
	GameProblemTextLead = 42

	GameQuietHeight = 64
	GameQuietRadius = 18
	GameQuietIcon   = 34
	GameQuietPad    = 24
	GameQuietText   = 72 // from the left edge
	GameQuietGap    = 26 // before the second text

	GameListTitle       = 96
	GameListTitleY      = 288
	GameListLineTop     = 311 // under the longest letter of the title
	GameListDetailY     = 344
	GameListNoticeGap   = 50
	GameListTop         = 384
	GameListRows        = 5
	GameListRow         = 110
	GameListRowHeight   = 100
	GameListRadius      = 18
	GameListIcon        = 56
	GameListIconLeft    = 26
	GameListTextLeft    = 112
	GameListTextRight   = 36
	GameListName        = 44 // from the top of a row to the baselines
	GameListWhen        = 81
	GameListIconRest    = 0.6 // of the accent, on a row without the focus
	GameListAbove       = 14  // from the arrow above to the first row
	GameListBelow       = 946
	GameListArrow       = 9 // half its width
	GameListCountMargin = 24
	GameListMark        = 28 // from the right edge of a row
)

// The Wolf apps and the pages that only tell something.
const (
	GameLoadingLong = 3 * time.Second // a load of Wolf apps says how long it can take

	GameAppSay       = 76  // from the title to what happens
	GameAppSayMore   = 126 // and to the line under that
	GameAppButton    = 48
	GameAppButtonLow = 170 // under those two lines
	GameAppIcon      = 92
	GameAppIconSmall = 72 // beside a name of three lines
	GameAppLetter    = 8  // so much larger is the letter of an app without an icon
	GameAppLines     = 3
	GameAppName      = 120 // letters, more than any title shows
	GameAppLine      = 33
	GameAppPad       = 18
	GameAppFoot      = 20  // under the last line of the name
	GameAppTop       = 0.3 // how much of its colour a tile takes
	GameAppBottom    = 0.1
	GameAppDim       = 0.76 // the light of a tile without the focus

	GameWordsText     = 72 // from the title
	GameWordsSize     = 34
	GameWordsLead     = 46
	GameWordsMore     = 56
	GameWordsMoreLead = 38
	GameWordsButton   = 44 // from the text to the button
	GameWordsNext     = 24 // between two buttons
	GameWordsNote     = 62 // from the first small line to the button
	GameWordsSteps    = 86
	GameWordsStep     = 70
	GameWordsStepSize = 32
	GameWordsStepLeft = 72
	GameWordsDisc     = 50 // behind a number
	GameWordsDiscTop  = 35 // above its baseline
	GameWordsDot      = 12
	GameWordsDotLeft  = 19
	GameWordsDotTop   = 16
	GameWordsLast     = 66 // from the last step to the button
	GameWordsAlone    = 52 // from the text to a button without steps
	GameDiscTint      = 0.2

	// The PIN that pairs this TV.
	GamePINSoon   = 30 * time.Second // it says that the PIN expires soon
	GamePINSize   = 184
	GamePINTop    = 290
	GamePINWidth  = 188
	GamePINPitch  = 212
	GamePINHeight = 226
	GamePINRadius = 20
	GamePINBase   = 178 // from the top of a box to its baseline
	GamePINUntil  = 580
	GamePINSteps  = 668
	GameDiscEdge  = 0.5
)

var (
	GameWordsTitles = []TitleFit{{96, 0, 1}, {76, 84, 2}}
	GamePINTitles   = []TitleFit{{54, 0, 1}}
	GameAppTitles   = []TitleFit{{96, 0, 1}, {76, 84, 2}, {64, 74, 2}, {54, 62, 2}, {44, 52, 3}} // above a grid
	GameAppTitle    = []TitleFit{{96, 0, 1}, {76, 0, 1}, {64, 0, 1}, {54, 0, 1}, {44, 0, 1}}     // that also says what happens
)

// GameAppInks give each Wolf app a colour of its own. They are equally light.
var GameAppInks = [...]color.NRGBA{hex(0xfab4c8), hex(0xfdb6aa), hex(0xf4be92), hex(0xe0c98a), hex(0xc3d394), hex(0xa3dbad),
	hex(0x8addcd), hex(0x85dae9), hex(0x97d3fd), hex(0xb6c9ff), hex(0xd3befa), hex(0xebb7e5)}
