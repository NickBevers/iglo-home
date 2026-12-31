package theme

import "time"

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
