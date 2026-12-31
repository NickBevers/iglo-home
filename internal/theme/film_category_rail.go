package theme

const (
	FilmClockWidth        = 144
	FilmRailWidth         = 350
	FilmRailGap           = 48
	FilmRailTop           = 137
	FilmRailRowHeight     = 54
	FilmRailRowGap        = 8
	FilmRailPitch         = FilmRailRowHeight + FilmRailRowGap
	FilmRailRows          = (FilmGridBottom - FilmRailTop + FilmRailRowGap) / FilmRailPitch
	FilmRailContentLeft   = Left + FilmRailWidth + FilmRailGap
	FilmRailPosterColumns = 4
)

const SettingsRailContentY = FilmRailTop

const (
	SectionHeaderCenterY = HeaderBaseline - ClockSize/3
	SettingsGearSize     = 58
	SettingsGearInset    = 13
	SettingsGearGap      = 24
	SectionHeaderRight   = Right
	SectionClockSlot     = 108
	SectionClockReach    = 12 // how far a wide time like 00:00 paints past its slot
	SectionHomeRight     = SectionHeaderRight - SectionClockSlot - SettingsGearGap
	SectionHomeLeft      = SectionHomeRight - SettingsGearSize
	SectionGearRight     = SectionHomeLeft - SettingsGearGap
	SectionGearLeft      = SectionGearRight - SettingsGearSize
	SectionMetadataRight = SectionGearLeft - SettingsGearGap
	SectionSearchRight   = SectionMetadataRight
	SectionSearchLeft    = SectionSearchRight - SettingsGearSize
	SectionSearchRadius  = 9
	SectionSearchStroke  = 3
	FilmRailHeadingRight = Right - ClockWidth - SettingsGearGap*4 - SettingsGearSize
)
