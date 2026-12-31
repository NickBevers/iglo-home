package hero

import (
	"image"
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// ink is where a line paints, when it begins at 0.
func ink(fonts *text.Fonts, size int, line string) (left, right int) {
	const margin = 200
	dst := image.NewRGBA(image.Rect(-margin, -2*size, theme.EventTextWidth+margin, size))
	fonts.Draw(dst, image.Point{}, size, theme.Text, line)
	left, right = margin, -margin
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] != 0 {
			x := i%dst.Stride/4 - margin
			left, right = min(left, x), max(right, x+1)
		}
	}
	return left, right
}

// A letter can reach past its width. What it paints there would stay behind.
func TestTextStaysInItsWidth(t *testing.T) {
	shared, err := New()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"Super II Shaq", strings.Repeat("Q", 40)}
	for _, end := range "qjgyfQJWRK/" {
		for count := range 14 {
			names = append(names, "Super I"+strings.Repeat("I", count)+" Sha"+string(end), strings.Repeat("Harbor ", count)+string(end)+"f")
		}
	}
	for _, name := range names {
		size, _, lines := shared.Title(name, theme.EventTitleSizes, 2)
		for _, line := range lines {
			if left, right := ink(shared.Bold, size, line); right > theme.EventTextWidth || left < -theme.GameTilePad {
				t.Errorf("title %q paints from %d to %d at size %d", line, left, right, size)
			}
		}
		if kept := strings.Join(lines, " "); kept != name && strings.Join(lines, "") != name && !strings.HasSuffix(kept, "…") {
			t.Errorf("title %q became %q", name, kept)
		}
		for _, line := range Wrap(shared.Regular, theme.SummarySize, theme.EventTextWidth, 2, strings.Repeat(name+" ", 5)) {
			if _, right := ink(shared.Regular, theme.SummarySize, line); right > theme.EventTextWidth {
				t.Errorf("detail %q paints up to %d", line, right)
			}
		}
	}
}

// Two editions can differ only at the end of one long word.
func TestEditionsStayApart(t *testing.T) {
	shared, err := New()
	if err != nil {
		t.Fatal(err)
	}
	word := strings.Repeat("港", 24)
	for name, sizes := range map[string][]theme.TitleFit{"page": theme.EventTitleSizes, "list": theme.GameListTitles} {
		_, _, red := shared.Title(word+"赤", sizes, theme.GameTitleLines)
		_, _, green := shared.Title(word+"緑", sizes, theme.GameTitleLines)
		if strings.Join(red, "") != word+"赤" || strings.Join(green, "") != word+"緑" {
			t.Errorf("%s: %q and %q", name, red, green)
		}
	}
	for _, line := range Wrap(shared.Bold, theme.MinText, 180, 3, word+"赤") {
		if shared.Bold.Reach(theme.MinText, line) > 180 {
			t.Errorf("%q is too long", line)
		}
	}
}
