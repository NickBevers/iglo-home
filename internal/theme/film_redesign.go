package theme

import "time"

// Series detail keeps the poster and playback actions fixed to the left of the episode list.
const (
	FilmSeriesResumeTimeout = 1200 * time.Millisecond
	FilmSeriesTop           = FilmNavTop
	FilmSeriesWidth         = 494
	FilmSeriesGap           = 64
	FilmSeriesEpisodesLeft  = Left + FilmSeriesWidth + FilmSeriesGap
	FilmSeriesPosterWidth   = 292
	FilmSeriesPosterHeight  = FilmSeriesPosterWidth * 3 / 2
	FilmSeriesCompactWidth  = 196
	FilmSeriesSynopsisLine  = 36
	FilmSeriesTitleSize     = 44
	FilmSeriesTitleLine     = 50
	FilmSeriesSummaryGap    = 28
	FilmSeriesActionHeight  = 76
	FilmSeriesActionGap     = 14
	FilmSeriesTabWidth      = 216
	FilmSeriesNavGap        = 16
	FilmSeriesNavCount      = 5
	FilmSeriesRowsTop       = FilmSeriesTop + FilmNavHeight + FilmSeriesNavGap
	FilmSeriesRowHeight     = 116
	FilmSeriesRowGap        = 12
	FilmSeriesThumbWidth    = 168
	FilmSeriesThumbHeight   = FilmSeriesThumbWidth * 9 / 16
	FilmSeriesRows          = (Bottom - FilmSeriesRowsTop + FilmSeriesRowGap) / (FilmSeriesRowHeight + FilmSeriesRowGap)
	FilmSeriesRowTitle      = 32
	FilmSeriesRowInset      = 12
	FilmSeriesRowTextGap    = 20

	FilmEmptyCenteredWidth = 906
	FilmPairingCardRadius  = 32
)

const (
	FilmLandingResumeTop       = FilmRailTop + 54
	FilmLandingResumeArtHeight = 150
	FilmLandingResumeHeight    = FilmLandingResumeArtHeight + 84
	FilmLandingShelfGap        = 74
	FilmLandingRecentHeight    = Bottom - FilmLandingResumeTop - 2*(FilmLandingResumeHeight+FilmLandingShelfGap)
	FilmLandingRecentArtHeight = FilmLandingRecentHeight - 84
	FilmLandingCardTitleSize   = 30
	FilmLandingHeadingGap      = 16
	FilmLandingEmptyHeight     = 136
)
