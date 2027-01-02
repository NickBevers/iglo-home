package theme

// The page of one film, episode or series. It shares the text column, the
// buttons and the cards with the Games pages and the home screen.
const (
	// The artwork of a title is asked for at the size of the screen.
	FilmBackdropWidth  = Width
	FilmBackdropHeight = Height
	// A primary picture only gives its colours and the start of a film.
	FilmPrimaryWidth  = 480
	FilmPrimaryHeight = 720
	FilmStillWidth    = 688
	FilmStillHeight   = 387

	// The backdrop fades into EventInk. EventVeil does so from the left.
	// Rows between which the bottom fade runs. A series has its cards below.
	// A film has nothing there, so its art goes further down.
	FilmVeilFrom       = 584
	FilmVeilEnd        = 869
	FilmDetailVeilFrom = 720
	FilmDetailVeilEnd  = Bottom

	FilmVeilTop  = 0.16
	FilmVeilDark = 0.6 // of the ink at the very top

	FilmButtonGap   = 21
	FilmProgressGap = 30  // from the buttons to the bar
	FilmProgressBar = 480 // wide
	FilmProgressTop = 8   // thick
	FilmLeftGap     = 24  // from the bar to the time left
	FilmNoticeGap   = 52
	FilmPageBottom  = Bottom - 16

	// A series has its seasons and episodes below the text.
	FilmSeriesTitleY   = 320
	FilmSeriesDetailY  = 376
	FilmSeriesLine     = 40
	FilmSeriesLines    = 3
	FilmSeriesActionY  = 492
	FilmSeriesSeasonY  = 608
	FilmSeriesCardTop  = HomeTileTop
	FilmSeriesPillRoom = 60 // for the arrows beside the seasons
)
