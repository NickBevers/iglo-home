package theme

import "image/color"

const (
	PlaybackTitleWidth           = 388
	PlaybackSettingsWidth        = 688
	PlaybackSettingsTop          = 186
	PlaybackSettingsPadding      = 44
	PlaybackSettingsTab          = 168
	PlaybackSettingsTabH         = 52
	PlaybackSettingsRow          = 70
	PlaybackSettingsAudioRow     = 96
	PlaybackSettingsRowGap       = 8
	PlaybackSettingsRows         = 4
	PlaybackSettingsScrim        = 138
	PlaybackSettingsRadius       = 18
	PlaybackSettingsButtonWidth  = 206
	PlaybackSettingsButtonHeight = 48
)

var (
	PlaybackDialogSurface = color.RGBA{R: 35, G: 39, B: 46, A: 255}
	PlaybackErrorSurface  = color.RGBA{R: 78, G: 34, B: 32, A: 255}
	PlaybackErrorBorder   = color.RGBA{R: 249, G: 156, B: 148, A: 255}
	PlaybackErrorInk      = color.RGBA{R: 255, G: 225, B: 220, A: 255}
)
