package theme

import "time"

const (
	SearchWidth         = 698
	SearchTitleY        = 209
	SearchDescriptionY  = 250
	SearchFieldTop      = 280
	SearchKeyTop        = 366
	SearchKeyHeight     = 62
	SearchKeyGap        = 10
	SearchSectionGap    = 16
	SearchPaneGap       = 40
	SearchResultsLeft   = Left + SearchWidth + SearchPaneGap
	SearchResultsTop    = BodyTop
	SearchResultsEnd    = HintTop - SearchResultNotice - 18
	SearchGroupHeight   = 48
	SearchGroupGap      = 20
	SearchCardGap       = 16
	SearchCardHeight    = 134
	SearchEpisodeHeight = 104
	SearchPosterWidth   = 72
	SearchPosterHeight  = 108
	SearchEpisodeWidth  = 126
	SearchSquareArt     = 76
	SearchStatusHeight  = 138
	SearchResultNotice  = 42
	SearchDebounce      = 300 * time.Millisecond
)
