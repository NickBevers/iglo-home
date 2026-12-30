// Package theme holds every colour, size and position of the TV menus.
package theme

import (
	"image/color"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
)

// The menus draw at 1920 by 1080. Nothing important sits within 5 percent
// of an edge, because TVs can crop that much.
const (
	Width  = display.Width
	Height = display.Height
	SafeX  = Width / 20
	SafeY  = Height / 20
	Left   = SafeX
	Right  = Width - SafeX
	Bottom = Height - SafeY

	// The smallest text anywhere on screen, readable from the sofa.
	MinText = 28
)

// Header: where you are on the left, the date and time on the right.
const (
	HeaderBaseline = SafeY + 54
	HeaderSize     = 40
	HeaderWidth    = 900
	ClockSize      = 40
	DateSize       = MinText
	DateGap        = 28
	ClockWidth     = 640
	HeaderSpacing  = 18

	ClockFormat = "15:04"
	DateFormat  = "Monday 2 January"
	Separator   = "  ›  "
)

// Body: the rail of destinations on the left, the open section on the right.
const (
	BodyTop    = 180
	BodyBottom = 950

	RailWidth     = 520
	RailRowHeight = 120
	RailRowGap    = 16
	RailLabelSize = 44
	RailLabelY    = 58
	RailDetailY   = 96

	RowPadding   = 40
	RowRadius    = 16
	FocusRing    = 4
	MarkerInset  = 16
	MarkerWidth  = 6
	MarkerHeight = 48

	// Text in the section lines up at PaneLeft. Its rows start RowPadding
	// before it, at PaneEdge, so their labels line up with the title.
	PaneLeft  = Left + RailWidth + 96
	PaneEdge  = PaneLeft - RowPadding
	PaneRight = Right

	TitleSize     = 64
	TitleBaseline = BodyTop + RailLabelY
	StatusSize    = 32
	StatusY       = TitleBaseline + 66
	StatusDot     = 14
	StatusGap     = 18

	SummarySize  = 34
	SummaryWidth = 1000
	SummaryY     = StatusY + 84
	SummaryLine  = 50
	PlannedGap   = 84
	PlannedSize  = 34
	PlannedLine  = 56
	CaptionSize  = MinText

	GroupTop       = StatusY + 52
	GroupWidth     = 360
	GroupRowHeight = 88
	GroupRowGap    = 8
	GroupLabelSize = 36
	GroupLabelY    = 56
	FactsLeft      = PaneLeft + GroupWidth + 64
	FactLabelY     = 30
	FactValueY     = 76
	FactValueSize  = 36
	FactPitch      = 104
)

// Hints: the keys that do something on the current screen.
const (
	HintTop        = Bottom - HintHeight
	HintHeight     = 48
	HintBaseline   = 34
	HintSize       = MinText
	HintCapPadding = 16
	HintCapRadius  = 10
	HintCapBorder  = 2
	HintLabelGap   = 16
	HintGap        = 48
)

var (
	Background      = color.RGBA{R: 18, G: 20, B: 23, A: 255}
	SelectedSurface = color.RGBA{R: 29, G: 33, B: 39, A: 255}
	FocusSurface    = color.RGBA{R: 38, G: 46, B: 56, A: 255}
	KeyBorder       = color.RGBA{R: 96, G: 104, B: 116, A: 255}
	Text            = color.RGBA{R: 245, G: 247, B: 250, A: 255}
	Secondary       = color.RGBA{R: 186, G: 194, B: 205, A: 255}
	Focus           = color.RGBA{R: 173, G: 216, B: 244, A: 255}
	Ready           = color.RGBA{R: 138, G: 212, B: 160, A: 255}
	Pending         = color.RGBA{R: 232, G: 188, B: 112, A: 255}
)

// Browser: list, details and poster on media screens.
const (
	BrowserTitleY        = 238
	BrowserNoticeY       = 302
	BrowserRowsY         = 342
	BrowserRows          = 6
	BrowserRowHeight     = 100
	BrowserListWidth     = 880
	BrowserGutter        = 64
	BrowserLabelSize     = 36
	BrowserLabelY        = 42
	BrowserSingleY       = 59
	BrowserDetailY       = 75
	BrowserDetailSize    = 34
	BrowserDetailLine    = 50
	BrowserPosterWidth   = 320
	BrowserPosterHeight  = 480
	BrowserEpisodeHeight = 180
	BrowserThumbWidth    = 100
	BrowserThumbHeight   = 84
	BrowserThumbInset    = 12
)

// Dashboard positions follow the TV's safe area.
const (
	DashboardHeaderHeight     = 150
	DashboardSettingsWidth    = 216
	DashboardSettingsTop      = 55
	DashboardSettingsBottom   = 122
	DashboardCardTop          = 164
	DashboardCardBottom       = 328
	DashboardCardGap          = 30
	DashboardCardTitle        = 66
	DashboardCardDetail       = 118
	DashboardMusicTop         = 360
	DashboardMusicBottom      = 458
	DashboardMusicCover       = 62
	DashboardChipHeight       = 42
	DashboardChipPadding      = 14
	DashboardIconSize         = 44
	DashboardBrandSize        = 52
	DashboardBrandGap         = 16
	DashboardShelfTitle       = 527
	DashboardShelfTop         = 556
	DashboardShelfBottom      = 920
	DashboardTiles            = 4
	DashboardTileGap          = 30
	DashboardTileWidth        = (Right - Left - (DashboardTiles-1)*DashboardTileGap) / DashboardTiles
	DashboardArtHeight        = 221
	DashboardProgressHeight   = 7
	DashboardTileTitle        = 284
	DashboardTileDetail       = 330
	DashboardPanelActionWidth = 318
	DashboardPaneInset        = 28
	DashboardPanPeriod        = 28 * time.Second
	DashboardPanInterval      = 180 * time.Millisecond
	DashboardMusicRefresh     = 5 * time.Second
	DashboardFilmsRefresh     = 30 * time.Second
	DashboardForestStrength   = 48
)

const DashboardShelfWithoutMusicOffset = DashboardMusicTop - DashboardMusicBottom - DashboardCardGap

var (
	DashboardBorder  = color.RGBA{R: 55, G: 63, B: 74, A: 255}
	DashboardTrack   = color.RGBA{R: 59, G: 69, B: 83, A: 255}
	DashboardOffline = color.RGBA{R: 236, G: 171, B: 154, A: 255}
)

// Music uses the dark palette of the dedicated Iglo Music web player.
const (
	MusicShortcutTop    = 890
	MusicShortcutHeight = 76
	MusicLibraryWidth   = 210
	MusicCoverTop       = 294
	MusicCoverSize      = 580
	MusicPanelLeft      = Left + MusicCoverSize + 104
	MusicTitleTop       = 385
	MusicTitleSize      = 72
	MusicMetaSize       = 36
	MusicArtistY        = 462
	MusicAlbumY         = 510
	MusicProgressY      = 576
	MusicProgressH      = 10
	MusicTimeY          = 632
	MusicControlsY      = 690
	MusicControlSize    = 100
	MusicControlGap     = 32
	MusicControlLabelY  = 846
	MusicNoticeY        = 1012
	MusicIconSize       = 30
	MusicIconStroke     = 6
)

var (
	MusicBackground = color.RGBA{R: 14, G: 21, B: 20, A: 255}
	MusicSurface    = color.RGBA{R: 23, G: 33, B: 32, A: 255}
	MusicRaised     = color.RGBA{R: 32, G: 45, B: 43, A: 255}
	MusicText       = color.RGBA{R: 238, G: 244, B: 241, A: 255}
	MusicMuted      = color.RGBA{R: 165, G: 181, B: 175, A: 255}
	MusicMint       = color.RGBA{R: 155, G: 224, B: 191, A: 255}
	MusicOnMint     = color.RGBA{R: 11, G: 59, B: 40, A: 255}
	MusicRangeTrack = color.RGBA{R: 95, G: 112, B: 107, A: 255}
)

// Playback uses the bottom tenth of mpv's 1920 by 1080 layout.
const (
	PlaybackPanelHeight    = Height / 10
	PlaybackGradientStep   = 2
	PlaybackTimeY          = Height - 73
	PlaybackTimeSize       = 34
	PlaybackTrackY         = Height - 55
	PlaybackTrackHeight    = 8
	PlaybackThumbWidth     = 4
	PlaybackThumbHeight    = 16
	PlaybackTextOutline    = 2
	PlaybackVisibility     = 4 * time.Second
	PlaybackFeedbackTime   = 900 * time.Millisecond
	PlaybackFeedbackRadius = 58
	PlaybackFeedbackIcon   = 40
	PlaybackFeedbackStroke = 11
)

var (
	PlaybackShade            = color.RGBA{R: 32, G: 33, B: 36, A: 255}
	PlaybackTrack            = color.RGBA{R: 112, G: 122, B: 136, A: 255}
	PlaybackTextOutlineColor = color.RGBA{R: 13, G: 15, B: 18, A: 255}
)

const (
	FilmScrollDuration = 180 * time.Millisecond
	FilmScrollInterval = 30 * time.Millisecond
)

// Games use deeper insets around covers, titles and console brands.
const (
	GameTileInset          = 20
	GameCoverSize          = FilmTileWidth - 2*GameTileInset
	GameCardHeight         = GameCoverSize + FilmLabelSize + MinText + 4*GameTileInset
	GameConsoleColumns     = 3
	GameConsoleHeight      = 480
	GameConsoleInset       = 24
	GameConsolePhotoHeight = 272
	GameConsoleLogoWidth   = 230
	GameConsoleLogoHeight  = 56
	GameConsoleLogoInset   = 12
	GameHistoryIconSize    = 168
	GameHistoryGap         = 40
)

var (
	GameConsoleSurface      = color.RGBA{R: 159, G: 26, B: 38, A: 255}
	GameConsoleFocusSurface = color.RGBA{R: 200, G: 31, B: 42, A: 255}
	GameConsoleDetail       = color.RGBA{R: 255, G: 228, B: 222, A: 255}
	GameConsoleLogoSurface  = color.RGBA{R: 228, G: 233, B: 240, A: 255}
	GameHistorySurface      = color.RGBA{R: 61, G: 65, B: 72, A: 255}
	GameHistoryFocusSurface = color.RGBA{R: 84, G: 88, B: 96, A: 255}
)

// Film galleries place artwork above two lines of readable metadata.
const (
	FilmColumns         = 5
	FilmListRows        = 4
	FilmListCardHeight  = 164
	FilmListThumbWidth  = 220
	FilmLandscapeHeight = 345
	FilmResumeColumns   = 4
	FilmNavColumns      = 6
	FilmGap             = 24
	FilmNavLongExtra    = 50
	FilmNavGap          = 12
	FilmNavTop          = 135
	FilmNavHeight       = 58
	FilmNavSearchWidth  = 164
	FilmTileInset       = 12
	FilmTileWidth       = (Right - Left - (FilmColumns-1)*FilmGap) / FilmColumns
	FilmGridTop         = 226
	FilmGridHeight      = 530
	FilmPosterHeight    = 400
	FilmGridBottom      = Bottom

	FilmResumeArtHeight = 214

	FilmLabelSize           = 34
	FilmProgressHeight      = 6
	FilmEmptyHeight         = 186
	FilmEmptyTop            = 374
	FilmEmptyHeadingGap     = 27
	FilmEmptyInset          = 48
	FilmEmptyIconPlate      = 80
	FilmEmptyIconSize       = 34
	FilmEmptyTextGap        = 32
	FilmEmptyTextLine       = 44
	FilmEmptyActionWidth    = 300
	FilmEmptyActionHeight   = 70
	FilmResultCardHeight    = 244
	FilmResultThumbHeight   = 192
	FilmResultHeadingHeight = 48
	FilmResultRowsPerView   = 2
)

const (
	LoadingTitleSize      = 48
	LoadingTitleWidth     = 650
	LoadingTitleLine      = 54
	LoadingTitleBaseline  = 578
	LoadingMetadataY      = 508
	LoadingStatusY        = 713
	LoadingCancelY        = 753
	LoadingCancelWidth    = 244
	LoadingCancelHeight   = 76
	LoadingCancelArrow    = 18
	LoadingCancelArrowGap = 16
	LoadingCancelStroke   = 4
	LoadingSpinnerY       = 337
	LoadingSpinnerRadius  = 89
	LoadingBrandSize      = 80
	LoadingSpinnerStroke  = 5
	LoadingSpinnerArc     = 90
	LoadingSpinnerStep    = 10
	LoadingTrackY         = 965
	LoadingTrackWidth     = 386
	LoadingTrackHeight    = 9
	LoadingTrackSegment   = 120
	LoadingBackdropShade  = 240
	LoadingInterval       = 45 * time.Millisecond
)

var LoadingSpinnerTrack = color.RGBA{R: 52, G: 65, B: 80, A: 255}

// Film and episode details reserve separate space for artwork and actions.
const (
	FilmDetailTop            = 174
	FilmDetailPosterWidth    = 480
	FilmDetailPosterHeight   = 720
	FilmDetailEpisodeWidth   = 688
	FilmDetailEpisodeHeight  = 387
	FilmDetailEpisodeTop     = 306
	FilmDetailGap            = 48
	FilmDetailTitleSize      = 56
	FilmDetailTitleLine      = 64
	FilmDetailTextSize       = 34
	FilmDetailTextLine       = 48
	FilmDetailActionWidth    = 460
	FilmDetailActionHeight   = 76
	FilmDetailActionGap      = 20
	FilmDetailActionInset    = 22
	FilmEpisodeTitleSize     = 46
	FilmEpisodeTitleLine     = 54
	FilmEpisodeTitleOffset   = 62
	FilmEpisodeActionsOffset = 104
	FilmEpisodeActionWidth   = FilmDetailActionWidth
	FilmEpisodeActionHeight  = 92
	FilmEpisodeNextWidth     = 288
	FilmEpisodeNextHeight    = 84
	FilmEpisodeActionGap     = 24
	FilmEpisodeBodyGap       = 60
	FilmEpisodeSummarySize   = 28
	FilmEpisodeSummaryLine   = 45
	FilmEpisodeCaptionGap    = 56
	FilmDetailIconSize       = 24
	FilmDetailIconGap        = 20
	FilmDetailIconStroke     = 3
	FilmDetailBackdropHeight = 486
	FilmDetailBackdropShade  = 223
)

// Pairing uses a centered card with the code beside the approval controls.
const (
	PairingWidth          = 960
	PairingHeight         = 548
	PairingInset          = 52
	PairingCodeWidth      = 360
	PairingCodeHeight     = 376
	PairingCodeInset      = 44
	PairingCodeSize       = 60
	PairingCodeBaseline   = 27
	PairingStatusBaseline = 89
	PairingGap            = 50
	PairingHeadingSize    = 34
	PairingBodySize       = 29
	PairingTextGap        = 12
	PairingLeading        = 8
	PairingButtonsTop     = 27
	PairingButtonHeight   = 79
	PairingButtonGap      = 18
	PairingCheckWidth     = 352
	PairingNewCodeWidth   = 320
	PairingButtonSize     = 30
	PairingIconGap        = 29
	PairingIconRadius     = 12
	PairingIconStroke     = 3
	PairingHeaderGap      = 14
)

var PairingPlate = color.RGBA{R: 35, G: 40, B: 47, A: 255}

// Settings uses a single column under its category tabs.
const (
	SettingsHeaderPad        = 12
	SettingsHeadingText      = 38
	SettingsClockText        = 32
	SettingsArrowSize        = 9
	SettingsArrowStroke      = 3
	SettingsArrowGap         = 11
	SettingsTabsY            = 132
	SettingsTabHeight        = 54
	SettingsTabText          = 27
	SettingsTabPad           = 25
	SettingsTabGap           = 17
	SettingsTabRadius        = 10
	SettingsContentY         = 224
	SettingsRadius           = 15
	SettingsRowPad           = 34
	SettingsLabelText        = 30
	SettingsLabelGap         = 24
	SettingsBodyText         = 27
	SettingsSectionText      = 33
	SettingsSectionHeight    = 59
	SettingsValueRow         = 86
	SettingsDetailRow        = 133
	SettingsGroupGap         = 45
	SettingsToggleRow        = 137
	SettingsHintInset        = 8
	SettingsHintY            = 51
	SettingsSwitchWidth      = 78
	SettingsSwitchHeight     = 45
	SettingsSwitchInset      = 6
	SettingsSwitchLabelWidth = 94
	SettingsSwitchLabelGap   = 24
	SettingsBadgeHeight      = 49
	SettingsBadgePad         = 22
)

var (
	SettingsPanel        = color.RGBA{R: 28, G: 32, B: 38, A: 255}
	SettingsSwitchOff    = color.RGBA{R: 44, G: 51, B: 62, A: 255}
	SettingsSwitchOnKnob = color.RGBA{R: 23, G: 47, B: 65, A: 255}
	SettingsReadyFill    = color.RGBA{R: 33, G: 46, B: 43, A: 255}
	SettingsReadyText    = color.RGBA{R: 210, G: 240, B: 229, A: 255}
)

const (
	SettingsOLEDGap        = 12
	SettingsOLEDLevelWidth = 180
	OLEDIdleDelay          = time.Minute
	OLEDFadeSteps          = 8
	OLEDFadeInterval       = 110 * time.Millisecond
)

const (
	SettingsBrightnessTrackHeight  = 8
	SettingsBrightnessTrackPadding = 32
	SettingsBrightnessSettle       = 250 * time.Millisecond
)
