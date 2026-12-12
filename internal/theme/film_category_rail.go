package theme

const (
	FilmClockWidth        = 144
	FilmRailWidth         = 350
	FilmRailGap           = 48
	FilmRailTop           = 137
	FilmRailSearchHeight  = 62
	FilmRailRowHeight     = 54
	FilmRailRowGap        = 8
	FilmRailCategoryTop   = FilmRailTop + FilmRailSearchHeight + 20
	FilmRailPitch         = FilmRailRowHeight + FilmRailRowGap
	FilmRailRows          = (FilmGridBottom - FilmRailCategoryTop + FilmRailRowGap) / FilmRailPitch
	FilmRailContentLeft   = Left + FilmRailWidth + FilmRailGap
	FilmRailPosterColumns = 4
)

const SettingsRailContentY = FilmRailTop

const (
	SectionHeaderCenterY = HeaderBaseline - ClockSize/3
	SettingsGearSize     = 58
	SettingsGearInset    = 13
	SettingsGearGap      = 24
	SectionHeaderRight   = Right - SettingsGearSize - SettingsGearGap
)
