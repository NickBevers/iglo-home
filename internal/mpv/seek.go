package mpv

import "time"

// Each tap keeps the preview open long enough to finish the sequence on a TV remote.
const seekTapWindow = 750 * time.Millisecond

type tapSeek struct {
	from      float64
	taps      int
	direction int
}

func (f *tapSeek) tap(position float64, direction int) int {
	if f.direction != direction {
		*f = tapSeek{from: position, direction: direction}
	}
	f.taps++
	switch f.taps {
	case 1:
		return direction * seekSeconds
	case 2:
		return direction * 30
	case 3:
		return direction * longSeekSeconds
	default:
		return direction * (f.taps - 2) * longSeekSeconds
	}
}

func (f tapSeek) target(jump int, duration float64) float64 {
	to := max(0, f.from+float64(jump))
	if duration > 0 {
		to = min(to, duration)
	}
	return to
}
