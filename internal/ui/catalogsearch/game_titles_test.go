package catalogsearch

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
)

func TestGameSearchFitsEveryTitleLine(t *testing.T) {
	screen, err := New()
	if err != nil {
		t.Fatal(err)
	}
	rows := []browser.Row{
		{Kind: "Game", Title: "Pokemon - Platinum Version (USA) (Rev 1)", Detail: "Nintendo DS"},
		{Kind: "Game", Title: strings.Repeat("W", 220) + " (Beta r13858)", Detail: "Nintendo DS"},
	}
	layout := screen.Layout([]Group{{Title: "Games", Count: len(rows), Wide: true, Compact: true}}, rows)
	if layout.cards[0].Dx() != resultsBounds.Dx() || layout.cards[1].Dy() <= layout.cards[0].Dy() || layout.Move(0, input.Down) != 1 || layout.Move(0, input.Left) != -1 {
		t.Fatalf("unexpected long-title layout: %+v", layout)
	}
	width := resultsBounds.Dx() - theme.SearchSquareArt - theme.SearchCardGap - 2*theme.FilmTileInset
	for i, lines := range layout.titles {
		if strings.Join(strings.Fields(strings.Join(lines, "")), "") != strings.Join(strings.Fields(rows[i].Title), "") {
			t.Fatalf("title %d lost text: %q", i, lines)
		}
		for _, line := range lines {
			if screen.bold.Width(theme.StatusSize, line) > width {
				t.Fatalf("title line does not fit: %q", line)
			}
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	screen.Draw(dst, View{GameScope: "Nintendo DS", Rows: rows, Layout: layout, Focus: 1, Selected: 1}, time.Time{})
}
