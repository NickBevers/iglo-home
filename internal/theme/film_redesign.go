package theme

import "time"

// Series browsing waits this long for what can be done without.
const (
	FilmSeriesResumeTimeout = 1200 * time.Millisecond
	FilmSeriesRows          = DashboardTiles // episodes side by side
	FilmSeriesNavCount      = 5              // season pills side by side
)
