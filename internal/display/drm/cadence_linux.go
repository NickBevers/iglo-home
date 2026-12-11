//go:build linux && (arm64 || amd64)

package drm

import (
	"fmt"
	"math"
)

// PlaybackMode finds a mode for the source cadence at the current resolution.
// An empty result lets the player use its usual mode.
func (d *Display) PlaybackMode(framesPerSecond float64) (mode, device, connectorName string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", "", ""
	}
	connector, err := connectorIDs(d.fd, d.pipe.connector.id, false)
	if err != nil {
		return "", "", ""
	}
	modes, _, err := connectorModes(d.fd, connector)
	if err != nil {
		return "", "", ""
	}
	mode = matchCadence(d.mode, modes, framesPerSecond)
	if mode == "" {
		return "", "", ""
	}
	return mode, d.device, d.pipe.name
}

func matchCadence(current modeInfo, modes []modeInfo, fps float64) string {
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 20 || fps > 60.1 {
		return ""
	}
	const tolerance = 0.0015
	var bestHz, bestError float64
	seen := make(map[int]bool, len(modes))
	for _, mode := range modes {
		if mode.width != current.width || mode.height != current.height || mode.clock == 0 || mode.htotal == 0 || mode.vtotal == 0 {
			continue
		}
		// Match mpv 0.40.0 mode_get_Hz and mode_match in drm_common.c,
		// checked on 2026-12-11. The integer DRM refresh omits fractional rates.
		hz := float64(mode.clock) * 1000 / (float64(mode.htotal) * float64(mode.vtotal))
		if mode.flags&modeInterlace != 0 {
			hz *= 2
		}
		if mode.flags&modeDblScan != 0 {
			hz /= 2
		}
		if mode.vscan > 1 {
			hz /= float64(mode.vscan)
		}
		// mpv selects the first timing with matching dimensions and rate.
		// A later progressive mode cannot override an earlier interlaced one.
		key := int(math.Round(hz * 100))
		if seen[key] {
			continue
		}
		seen[key] = true
		if mode.flags&(modeInterlace|modeDblScan) != 0 || mode.vscan > 1 {
			continue
		}
		multiple := math.Round(hz / fps)
		if multiple < 1 || hz > 60.1 {
			continue
		}
		delta := math.Abs(hz/(fps*multiple) - 1)
		if delta > tolerance {
			continue
		}
		if bestHz == 0 || delta < bestError || (delta == bestError && hz < bestHz) {
			bestHz, bestError = hz, delta
		}
	}
	if bestHz == 0 {
		return ""
	}
	return fmt.Sprintf("%dx%d@%.2f", current.width, current.height, math.Round(bestHz*100)/100)
}
