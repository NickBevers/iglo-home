package theme

import "image/color"

const (
	MusicBrowseTop          = 218
	MusicBrowseHeading      = 48
	MusicBrowseSongHeight   = 99
	MusicBrowseCardHeight   = (Bottom - MusicBrowseTop - MusicBrowseGap) / 2
	MusicBrowseCoverHeight  = 284
	MusicBrowseGap          = 18
	MusicBrowseDot          = 5
	MusicBrowseInset        = 12
	MusicBrowseEmptyMark    = 320
	MusicBrowseEmptyOpacity = 96
	MusicBrowsePlaylistMark = 190
	MusicBrowseTrackInset   = 24
	MusicActionIconSize     = 22
	MusicActionIconStroke   = 3
	MusicActionIconGap      = 10
	MusicBrowseTabsTop      = FilmRailTop
	MusicBrowseTabsHeight   = 56
)

const (
	MusicAlbumCoverSize  = 392
	MusicAlbumPanelGap   = 42
	MusicAlbumTracksLeft = Left + MusicAlbumCoverSize + MusicAlbumPanelGap
	MusicAlbumTextGap    = 42
)

const (
	MusicQueueTop            = Height / 4
	MusicQueueInset          = 24
	MusicQueueHeaderTop      = MusicQueueTop + MusicQueueInset
	MusicQueueActionsHeading = 174
	MusicQueueHeading        = 140
	MusicQueueControl        = 76
	MusicQueueControlsRight  = Right - SettingsGearSize - SettingsGearGap
	MusicQueueGap            = 28
	MusicQueueScrim          = 150
	MusicQueueGlyph          = 14
	MusicQueueStroke         = 4

	MusicDiscoveryTop        = MusicBrowseTabsTop
	MusicDiscoveryCardHeight = (Bottom - MusicDiscoveryTop - 2*MusicBrowseGap) / 3
	MusicDiscoveryHeroHeight = 242
	MusicDiscoveryInset      = 30
	MusicDiscoveryArtSize    = 210
	MusicDiscoveryCardArt    = 250
	MusicDiscoveryFadeSteps  = 16
	MusicDiscoveryTitle      = 44
	MusicDiscoveryLineGap    = 33
	MusicDiscoveryLines      = 7
)

var MusicDiscoveryTones = [...]color.RGBA{
	{R: 72, G: 99, B: 123, A: 255},
	{R: 65, G: 115, B: 101, A: 255},
	{R: 122, G: 87, B: 92, A: 255},
}
