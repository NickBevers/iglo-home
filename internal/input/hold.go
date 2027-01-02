package input

import "time"

// homeHoldTime is long enough to be no accident in the middle of a game.
const homeHoldTime = time.Second

// homeHold times the Home button of one controller. The reader asks it, so
// nothing runs beside that.
type homeHold struct {
	due time.Time // zero while there is nothing to wait for
}

// key takes a press, a release or a repeat. Most controllers send no repeats.
func (h *homeHold) key(value int32, now time.Time) {
	switch value {
	case 0:
		h.end()
	case 1:
		h.due = now.Add(homeHoldTime)
	}
}

func (h *homeHold) end() { h.due = time.Time{} }

// take says once that the button was held.
func (h *homeHold) take(now time.Time) bool {
	if h.due.IsZero() || now.Before(h.due) {
		return false
	}
	h.end()
	return true
}
