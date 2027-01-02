package theme

import "image/color"

// The lists of Films and series: large text, a row of pills and a shelf below.
const (
	FilmPillTop     = 404
	FilmShelfTop    = 496
	FilmShelfBottom = Bottom // the next line looks out until here
	FilmPeek        = 60     // of a next shelf, or it is not drawn at all

	FilmPosterColumns    = 9
	FilmCardGap          = 30 // between posters
	FilmWideGap          = HomeTileGap
	FilmRowGap           = 24
	FilmPosterCardWidth  = (Right - Left - (FilmPosterColumns-1)*FilmCardGap) / FilmPosterColumns
	FilmPosterCardHeight = FilmPosterCardWidth * 3 / 2
	FilmWideWidth        = (Right - Left - (FilmResumeColumns-1)*FilmWideGap) / FilmResumeColumns
	FilmWideHeight       = FilmWideWidth * 9 / 16

	FilmLabelFade   = 110 // the shade behind the name on a card
	FilmLabelPad    = 14
	FilmBarBack     = 4  // the dark edge around a progress bar
	FilmBadge       = 40 // the mark of a watched title
	FilmBadgeStroke = 3
	FilmCardLines   = 4  // of a name on a card without artwork
	FilmNameTop     = 52 // first line of that name

	FilmShelvesTop   = 490
	FilmShelfHeading = 34                                                // baseline of the heading of a shelf
	FilmShelfCards   = FilmShelfHeading + GameTileTop - GameRecentShelfY // as in Games // from the top of a shelf to its cards
	FilmShelfGap     = 24
	FilmShelfEmpty   = 80 // a shelf with a message and no cards

	FilmShadeMost    = 224      // of 256
	FilmColours      = 512      // pieces of artwork with known colours
	FilmPictureBytes = 16 << 20 // of pictures of cards that stay ready
	FilmPictureSpare = 4        // pixels that artwork may be off its card

	FilmListLeadGap = 60 // from the title to the line below it
	FilmEmptyLine   = 40
)

// FilmListTitles end above the pills. FilmEmptyTitles also leave room for two
// lines of explanation.
var (
	FilmListTitles  = []TitleFit{{96, 0, 1}, {64, 72, 2}, {54, 62, 2}}
	FilmEmptyTitles = []TitleFit{{76, 0, 1}, {54, 62, 2}}
)

// FilmProgressInk is one colour for all progress, the accent of the plain igloo.
var FilmProgressInk = color.RGBA(GameIgloo.Inks[GameAccent])
