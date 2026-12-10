package home

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

var (
	updateGolden = flag.Bool("update", false, "refresh the home image fixture")
	fixtureTime  = time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC)
)

func newFixture(t testing.TB) (*Screen, *image.RGBA) {
	t.Helper()
	screen, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return screen, image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
}

func TestHomeGolden(t *testing.T) {
	screen, frame := newFixture(t)
	screen.Draw(frame, Films, fixtureTime)
	const path = "testdata/home.png"
	if *updateGolden {
		var out bytes.Buffer
		if err := png.Encode(&out, frame); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	golden, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if golden.Bounds() != frame.Bounds() {
		t.Fatalf("frame bounds %v, want %v", frame.Bounds(), golden.Bounds())
	}

	var changed int
	for y := range theme.Height {
		for x := range theme.Width {
			want := color.RGBAModel.Convert(golden.At(x, y)).(color.RGBA)
			got := frame.RGBAAt(x, y)
			if tooDifferent(got.R, want.R) || tooDifferent(got.G, want.G) || tooDifferent(got.B, want.B) || tooDifferent(got.A, want.A) {
				changed++
			}
		}
	}
	const allowedPixels = theme.Width * theme.Height / 1000
	if changed > allowedPixels {
		t.Fatalf("%d pixels differ from the home fixture, allowing %d", changed, allowedPixels)
	}
}

func tooDifferent(a, b uint8) bool {
	diff := int(a) - int(b)
	return diff < -3 || diff > 3
}

func TestHomeDamage(t *testing.T) {
	screen, frame := newFixture(t)
	screen.Draw(frame, Films, fixtureTime)
	previous := bytes.Clone(frame.Pix)

	focus := append(screen.DrawFocus(frame, Films, Games), screen.DrawOrbit(frame, Games))
	if len(focus) != 3 || focus[0].Overlaps(focus[1]) || focus[0].Overlaps(focus[2]) || focus[1].Overlaps(focus[2]) {
		t.Fatalf("focus must damage the scene and two disjoint tiles, got %v", focus)
	}
	nextTime := fixtureTime.Add(time.Minute)
	clock := screen.DrawTime(frame, nextTime)
	for y := range theme.Height {
		for x := range theme.Width {
			point := image.Pt(x, y)
			offset := frame.PixOffset(x, y)
			if !point.In(focus[0]) && !point.In(focus[1]) && !point.In(focus[2]) && !point.In(clock) &&
				!bytes.Equal(frame.Pix[offset:offset+4], previous[offset:offset+4]) {
				t.Fatalf("pixel at %v changed outside the reported damage", point)
			}
		}
	}

	_, full := newFixture(t)
	screen.Draw(full, Games, nextTime)
	if !bytes.Equal(frame.Pix, full.Pix) {
		t.Fatal("partial drawing differs from a full redraw")
	}
}

func BenchmarkHomeFull(b *testing.B) {
	screen, frame := newFixture(b)
	screen.Draw(frame, Films, fixtureTime)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		screen.Draw(frame, i%TileCount, fixtureTime)
	}
}

func BenchmarkHomeFocus(b *testing.B) {
	screen, frame := newFixture(b)
	screen.Draw(frame, Films, fixtureTime)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		screen.DrawFocus(frame, i%TileCount, (i+1)%TileCount)
		screen.DrawOrbit(frame, float64((i+1)%TileCount))
	}
}
