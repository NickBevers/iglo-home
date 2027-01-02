package input

import (
	"testing"
	"time"
)

func TestHomeHold(t *testing.T) {
	start := time.Now()
	const almost = homeHoldTime - time.Millisecond
	type step struct {
		at    time.Duration
		value int32 // -1 asks
		want  bool
	}
	for name, steps := range map[string][]step{
		"never pressed":       {{0, -1, false}, {time.Hour, -1, false}},
		"short":               {{0, 1, false}, {100 * time.Millisecond, 0, false}, {homeHoldTime, -1, false}},
		"held":                {{0, 1, false}, {almost, -1, false}, {homeHoldTime, -1, true}, {2 * homeHoldTime, -1, false}, {3 * homeHoldTime, 0, false}, {4 * homeHoldTime, -1, false}},
		"released in time":    {{0, 1, false}, {almost, 0, false}, {homeHoldTime, -1, false}},
		"repeats add no time": {{0, 1, false}, {almost, 2, false}, {homeHoldTime, -1, true}, {homeHoldTime + almost, 2, false}, {2 * homeHoldTime, -1, false}},
		"two presses":         {{0, 1, false}, {almost, 0, false}, {almost, 1, false}, {homeHoldTime, -1, false}, {almost + homeHoldTime, -1, true}},
	} {
		var hold homeHold
		for _, s := range steps {
			if s.value >= 0 {
				hold.key(s.value, start.Add(s.at))
			} else if got := hold.take(start.Add(s.at)); got != s.want {
				t.Errorf("%s: held at %s is %v", name, s.at, got)
			}
		}
	}
}
