package dialog

import (
	"strings"
	"testing"
)

func TestBrokenLinesKeepEveryLetter(t *testing.T) {
	measure := func(s string) int { return len(s) }
	const label = "a bbbbbbbbbbbbbbbbbbbbbbb cc ddddddddd e"
	for _, tight := range []bool{false, true} {
		lines := Break(measure, 10, label, tight)
		for _, line := range lines {
			if len(line) > 10 {
				t.Error("too wide", line)
			}
		}
		plain := func(s string) string { return strings.ReplaceAll(s, " ", "") }
		if plain(strings.Join(lines, "")) != plain(label) {
			t.Errorf("lost text in %q", lines)
		}
	}
}
