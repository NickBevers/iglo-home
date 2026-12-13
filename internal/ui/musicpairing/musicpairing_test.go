package musicpairing

import (
	"testing"
	"time"
)

func TestRemaining(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := State{ExpiresAt: now.Add(5 * time.Minute)}
	for elapsed, expected := range map[time.Duration]int{
		0: 300, time.Second: 299, 5*time.Minute - time.Millisecond: 1,
		5 * time.Minute: 0, 6 * time.Minute: 0,
	} {
		if got := s.Remaining(now.Add(elapsed)); got != expected {
			t.Errorf("at %v: got %d seconds, want %d", elapsed, got, expected)
		}
	}
}
