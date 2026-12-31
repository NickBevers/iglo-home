package theme

import "time"

// The categories of a console, above its games.
const (
	GameGroupWait   = 90 * time.Millisecond // a category rests before its games are asked for
	GameGroupTop    = 500
	GameGroupHeight = 64
	GameGroupPad    = 28 // on each side of a name
	GameGroupGap    = 12
	GameGroupText   = 34
	GameGroupRadius = 18
	GameGroupEdge   = 2 // around the name while something else has the keys
	GameGroupRight  = 1716
	GameGroupDetail = 58 // from the title to the line below it
	GameGroupTiles  = 596
	GameGroupAlone  = 500 // the tiles of a console with one category
	GameSurpriseY   = 404
	GameSurprises   = 4   // tries for another game than the last one
	GameGroupFade   = 836 // the second row of tiles sinks away from here
	GameGroupEnd    = 934 // and is gone here
)

// A held arrow goes through a long list by letter, and shows it large.
const (
	GameLetterGames  = 70 // a shorter list goes on by row
	GameLetterAfter  = 7  // repeats by row
	GameLetterEvery  = 3
	GameLetterShown  = 700 * time.Millisecond
	GameLetterLeft   = 1560
	GameLetterTop    = 212
	GameLetterWidth  = 264
	GameLetterHeight = 200
	GameLetterRadius = 28
	GameLetterSize   = 128
)

// GameGroupTitles keep the name of a category on one line.
var GameGroupTitles = []TitleFit{{112, 0, 1}, {96, 0, 1}, {84, 0, 1}, {76, 0, 1}, {64, 0, 1}, {54, 0, 1}, {44, 0, 1}}
