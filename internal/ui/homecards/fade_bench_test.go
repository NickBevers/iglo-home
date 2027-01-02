package homecards

import (
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// BenchmarkFadeFrame is one frame of a fade behind the home screen. The app
// never changes its scene, so the benchmark does it.
func BenchmarkFadeFrame(b *testing.B) {
	s, err := New(newScreen(b).sections)
	if err != nil {
		b.Fatal(err)
	}
	frame := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
	shown := image.NewRGBA(frame.Rect)
	now := time.Date(2026, 12, 12, 20, 42, 0, 0, time.UTC)
	content := Content{Library: Connected, Resume: titles(5)}
	s.Draw(frame, content, 0, now, true)
	looks := [2]gamescene.Look{gamescene.LookOf(gamescene.Igloo, gamescene.Page), gamescene.LookOf(gamescene.Harbour, gamescene.Page)}
	at := 0
	b.ReportAllocs()
	for b.Loop() {
		if !s.stage.Changing() {
			b.StopTimer()
			at = 1 - at
			s.stage.Fade(frame, looks[at], now, true, true, nil)
			s.stage.Paint(frame, frame.Rect)
			s.drawLarge(frame)
			s.drawShelf(frame)
			b.StartTimer()
		}
		now = now.Add(theme.GameChangeFrame)
		for _, area := range s.Advance(frame, now) {
			draw.Draw(shown, area, frame, area.Min, draw.Src)
		}
	}
}
