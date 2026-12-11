//go:build linux && (arm64 || amd64)

package drm

import (
	"math"
	"testing"
)

func TestMatchCadence(t *testing.T) {
	current := modeInfo{width: 3840, height: 2160}
	at := func(clock uint32, horizontalTotal uint16) modeInfo {
		return modeInfo{width: 3840, height: 2160, htotal: horizontalTotal, vtotal: 2250, clock: clock}
	}
	modes := []modeInfo{
		at(594000, 4400), at(593407, 4400), at(297000, 5500),
		at(296703, 5500), at(297000, 5280), at(594000, 5280),
		{width: 1920, height: 1080, htotal: 2750, vtotal: 1125, clock: 74250},
	}
	for _, tc := range []struct {
		fps  float64
		want string
	}{
		{24, "3840x2160@24.00"},
		{24000.0 / 1001, "3840x2160@23.98"},
		{25, "3840x2160@25.00"},
		{50, "3840x2160@50.00"},
		{60000.0 / 1001, "3840x2160@59.94"},
		{60, "3840x2160@60.00"},
		{27, ""},
		{0, ""},
		{math.Inf(1), ""},
	} {
		if got := matchCadence(current, modes, tc.fps); got != tc.want {
			t.Errorf("%f fps: mode %q, want %q", tc.fps, got, tc.want)
		}
	}
}

func TestMatchCadenceSkipsInterlacedFirstMatch(t *testing.T) {
	current := modeInfo{width: 1920, height: 1080}
	interlaced := modeInfo{width: 1920, height: 1080, htotal: 2640, vtotal: 1125, clock: 74250, flags: modeInterlace}
	progressive := modeInfo{width: 1920, height: 1080, htotal: 2640, vtotal: 1125, clock: 148500}
	if got := matchCadence(current, []modeInfo{interlaced, progressive}, 50); got != "" {
		t.Errorf("selected a mode resolved by mpv to interlaced timing: %q", got)
	}
}
