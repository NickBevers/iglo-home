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

// Search keyboard dimensions.
const (
	SearchKeyWidth    = 110
	SearchKeyHeight   = 84
	SearchKeyGap      = 8
	SearchKeyBaseline = 53
)

// The launcher keeps navigation outside the animated part of the frame.
const (
	LauncherHeroTop        = 216
	LauncherHeroHeight     = 454
	LauncherSettingsWidth  = 180
	LauncherSettingsTop    = 138
	LauncherSettingsBottom = 194
	LauncherSettingsLabel  = 37
	LauncherCardTop        = 700
	LauncherCardBottom     = 910
	LauncherCardGap        = 24
	LauncherCardLabel      = 92
	LauncherCardStatus     = 145
	LauncherPanPeriod      = 28 * time.Second
	LauncherPanInterval    = 160 * time.Millisecond
)

// Music uses the dark palette of the dedicated Iglo Music web player.
const (
	MusicTabsTop       = 156
	MusicTabsWidth     = 780
	MusicTabHeight     = 72
	MusicTabGap        = 12
	MusicCoverTop      = 294
	MusicCoverSize     = 580
	MusicPanelLeft     = Left + MusicCoverSize + 104
	MusicTitleTop      = 385
	MusicTitleSize     = 72
	MusicMetaSize      = 36
	MusicArtistY       = 462
	MusicAlbumY        = 510
	MusicProgressY     = 576
	MusicProgressH     = 10
	MusicTimeY         = 632
	MusicControlsY     = 690
	MusicControlSize   = 100
	MusicControlGap    = 32
	MusicControlLabelY = 846
	MusicNoticeY       = 932
	MusicIconSize      = 30
	MusicIconStroke    = 6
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

// Film galleries place artwork above two lines of readable metadata.
const (
	FilmColumns     = 5
	FilmGap         = 24
	FilmTileWidth   = (Right - Left - (FilmColumns-1)*FilmGap) / FilmColumns
	FilmNavTop      = 156
	FilmNavHeight   = 68
	FilmShelfY      = 304
	FilmTileTop     = 344
	FilmTileBottom  = 790
	FilmTileInset   = 12
	FilmArtHeight   = 328
	FilmTitleY      = FilmTileTop + 379
	FilmDetailY     = FilmTileTop + 419
	FilmLabelSize   = 34
	FilmSummaryTop  = 846
	FilmSummaryLine = 39
)
