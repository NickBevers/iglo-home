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

// Hints: the keys that stop a game or an app. Nothing else needs them.
const (
	HintTop        = Bottom - HintHeight
	HintHeight     = 40
	HintBaseline   = 29
	HintSize       = MinText
	HintCapPadding = 16
	HintCapRadius  = 10
	HintCapBorder  = 2
	HintLabelGap   = 16
	HintGap        = 48

	// A message of the home screen stands under its cards.
	NoticeTop      = Bottom - 30
	NoticeBaseline = 22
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

// The home screen asks for this much and this often.
const (
	DashboardTiles        = 5
	DashboardMusicRefresh = 5 * time.Second
	DashboardFilmsRefresh = 30 * time.Second
)

var (
	DashboardBorder  = color.RGBA{R: 55, G: 63, B: 74, A: 255}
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
	GameCoverSize = FilmTileWidth - 40 // the cover that Moonlight gets
)

// Film galleries place artwork above two lines of readable metadata.
const (
	FilmColumns       = 5 // of the room for a thumbnail in the other lists
	FilmPosterHeight  = 400
	FilmResumeColumns = DashboardTiles
	FilmGap           = 24
	FilmTileInset     = 12
	FilmTileWidth     = (Right - Left - (FilmColumns-1)*FilmGap) / FilmColumns

	FilmProgressHeight = 6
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

// The sign-in has its steps and buttons on the left and the code in a card.
const (
	PairingCardLeft    = 1064
	PairingCardTop     = 190
	PairingCardBottom  = 884
	PairingInset       = 52
	PairingCodeSize    = 104
	PairingAddressSize = 44
	PairingGap         = 50
	PairingTextGap     = 16
	PairingLeading     = 8
	PairingButtonsTop  = 700
)

// A page of Films and series with nothing but words.
const (
	FilmNoticeTitle  = 300
	FilmNoticeText   = 500
	FilmNoticeButton = 700
)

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
