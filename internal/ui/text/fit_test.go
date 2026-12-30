package text

import (
	"strings"
	"testing"
	"time"
)

func TestFitKeepsTheLongestPrefix(t *testing.T) {
	fonts, err := New()
	if err != nil {
		t.Fatal(err)
	}
	slow := func(size, width int, label string) string {
		if fonts.Width(size, label) <= width {
			return label
		}
		letters := []rune(label)
		for len(letters) > 0 && fonts.Width(size, string(letters)+"…") > width {
			letters = letters[:len(letters)-1]
		}
		return string(letters) + "…"
	}
	for _, label := range []string{"", "Pokémon Emerald", "AVAVA To. Yes, WAVE", "Super Mario Advance 4: Super Mario Bros. 3", "漢字のタイトル mixed"} {
		for width := 0; width < 800; width += 7 {
			if got, want := fonts.Fit(32, width, label), slow(32, width, label); got != want {
				t.Errorf("%q in %d: %q, want %q", label, width, got, want)
			}
		}
	}
	start := time.Now()
	for _, count := range []int{2000, 100000, 1 << 20} {
		for _, word := range []string{"Long title ", "W"} {
			label := strings.Repeat(word, count)
			if got, want := fonts.Fit(32, 800, label), slow(32, 800, label[:200]); got != want {
				t.Errorf("%d times %q: %d bytes, want %q", count, word, len(got), want)
			}
		}
	}
	if took := time.Since(start); took > time.Second {
		t.Error("a long title took", took)
	}
}
