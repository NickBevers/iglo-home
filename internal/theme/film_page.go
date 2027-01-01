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
	// A film has nothing there, so its art goes further down, to the key hints.
	FilmVeilFrom       = 540
	FilmVeilEnd        = 821
	FilmDetailVeilFrom = 680
	FilmDetailVeilEnd  = 981

	FilmVeilTop  = 0.16
	FilmVeilDark = 0.6 // of the ink at the very top

	FilmButtonGap   = 21
	FilmProgressGap = 30  // from the buttons to the bar
	FilmProgressBar = 480 // wide
	FilmProgressTop = 8   // thick
	FilmLeftGap     = 24  // from the bar to the time left
	FilmNoticeGap   = 52
	FilmPageBottom  = HintTop - 16

	// A series has its seasons and episodes below the text.
	FilmSeriesTitleY   = 296
	FilmSeriesDetailY  = 352
	FilmSeriesLine     = 40
	FilmSeriesLines    = 3
	FilmSeriesActionY  = 456
	FilmSeriesSeasonY  = 566
	FilmSeriesCardTop  = HomeTileTop
	FilmSeriesPillRoom = 60 // for the arrows beside the seasons
)
