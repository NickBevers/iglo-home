package mpv

import "time"

const forwardTapWindow = 450 * time.Millisecond

type forwardSeek struct {
	from float64
	taps int
}

func (f *forwardSeek) tap(position float64) int {
	if f.taps == 0 {
		f.from = position
	}
	f.taps++
	switch f.taps {
	case 1:
		return seekSeconds
	case 2:
		return 30
	case 3:
		return longSeekSeconds
	default:
		return (f.taps - 2) * longSeekSeconds
	}
}

func (f forwardSeek) target(jump int, duration float64) float64 {
	to := f.from + float64(jump)
	if duration > 0 {
		to = min(to, duration)
	}
	return to
}
