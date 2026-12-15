package playback

import (
	"fmt"
	"image/color"
	"net/http"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Share the TV theme rather than keeping a separate browser palette and scale.
func playbackTheme(w http.ResponseWriter, _ *http.Request) {
	hex := func(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	width := func(pixels int) float64 { return 100 * float64(pixels) / theme.Width }
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	fmt.Fprintf(w, `.browser-playback {
		--text: %s;
		--outline: %s;
		--shade: %s;
		--track: %s;
		--focus: %s;
		--transport: %s;
		--on-transport: %s;
		--inset: %.3fcqw;
		--time-size: %.3fcqw;
		--track-height: %.3fcqw;
		--thumb-width: %.3fcqw;
		--thumb-height: %.3fcqw;
		--transport-size: %.3fcqw;
		--transport-icon: %.3fcqw;
		--transport-stroke: %.3fcqw;
		--panel-height: %.3fcqh;
		--track-bottom: %.3fcqh;
		--title-width: %.3fcqw;
	}`, hex(theme.Text), hex(theme.PlaybackTextOutlineColor), hex(theme.PlaybackShade),
		hex(theme.PlaybackTrack), hex(theme.Focus), hex(theme.MusicMint), hex(theme.MusicOnMint),
		width(theme.Left), width(theme.PlaybackTimeSize), width(theme.PlaybackTrackHeight),
		width(theme.PlaybackThumbWidth), width(theme.PlaybackThumbHeight),
		width(theme.PlaybackFeedbackRadius*2), width(theme.PlaybackFeedbackIcon), width(theme.PlaybackFeedbackStroke),
		100*float64(theme.PlaybackPanelHeight)/theme.Height, 100*float64(theme.Height-theme.PlaybackTrackY)/theme.Height,
		width(theme.PlaybackTitleWidth))
}
