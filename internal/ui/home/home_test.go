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
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

var (
	updateGolden = flag.Bool("update", false, "refresh the home image fixture")
	fixtureTime  = time.Date(2026, 12, 10, 19, 42, 0, 0, time.UTC)
	// Fixed values, so the fixture is the same on every machine.
	fixtureBuild = Build{
		Version:  "Development build 0123abcd",
		Output:   "Web 1920 × 1080",
		Platform: "linux arm64",
		Go:       "go1.25.0",
	}
)

func newFixture(t testing.TB) (*Screen, *image.RGBA) {
	t.Helper()
	screen, err := New(Sections(fixtureBuild))
	if err != nil {
		t.Fatal(err)
	}
	return screen, image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
}

func TestHomeGolden(t *testing.T) {
	screen, frame := newFixture(t)
	screen.Draw(frame, View{}, fixtureTime)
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

// Each move must change pixels only inside the regions it reports, and end
// with the same frame as a full redraw.
func TestHomeDamage(t *testing.T) {
	moves := []struct {
		name     string
		from, to View
	}{
		{"rail down", View{Section: Films}, View{Section: Music}},
		{"rail onto settings", View{Section: Games}, View{Section: Settings}},
		{"enter settings", View{Section: Settings}, View{Section: Settings, InPane: true}},
		{"next group", View{Section: Settings, InPane: true}, View{Section: Settings, Group: 2, InPane: true}},
		{"leave settings", View{Section: Settings, Group: 2, InPane: true}, View{Section: Settings, Group: 2}},
		{"home from settings", View{Section: Settings, Group: 3, InPane: true}, View{}},
	}
	screen, frame := newFixture(t)
	_, full := newFixture(t)
	for _, move := range moves {
		t.Run(move.name, func(t *testing.T) {
			screen.Draw(frame, move.from, fixtureTime)
			previous := bytes.Clone(frame.Pix)
			damage := screen.Update(frame, move.from, move.to)
			if len(damage) == 0 {
				t.Fatal("a move must report damage")
			}
			unchangedOutside(t, frame, previous, damage)
			screen.Draw(full, move.to, fixtureTime)
			if !bytes.Equal(frame.Pix, full.Pix) {
				t.Fatal("partial drawing differs from a full redraw")
			}
		})
	}

	t.Run("clock", func(t *testing.T) {
		screen.Draw(frame, View{}, fixtureTime)
		previous := bytes.Clone(frame.Pix)
		next := fixtureTime.Add(time.Minute)
		unchangedOutside(t, frame, previous, []image.Rectangle{screen.DrawTime(frame, next)})
		screen.Draw(full, View{}, next)
		if !bytes.Equal(frame.Pix, full.Pix) {
			t.Fatal("partial clock differs from a full redraw")
		}
	})
}

func unchangedOutside(t *testing.T, frame *image.RGBA, previous []byte, damage []image.Rectangle) {
	t.Helper()
	for y := range theme.Height {
		for x := range theme.Width {
			point := image.Pt(x, y)
			inside := false
			for _, region := range damage {
				inside = inside || point.In(region)
			}
			offset := frame.PixOffset(x, y)
			if !inside && !bytes.Equal(frame.Pix[offset:offset+4], previous[offset:offset+4]) {
				t.Fatalf("pixel at %v changed outside the reported damage %v", point, damage)
			}
		}
	}
}

// Every text must fit its box, with the longest values this build can show.
func TestTextFits(t *testing.T) {
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	fits := func(size, width int, label string) {
		t.Helper()
		if got := fonts.Width(size, label); got > width {
			t.Errorf("%q at %d px is %d px wide, room for %d", label, size, got, width)
		}
	}
	railText := theme.RailWidth - 2*theme.RowPadding
	paneText := theme.PaneRight - theme.PaneLeft
	for _, section := range Sections(fixtureBuild) {
		fits(theme.RailLabelSize, railText, section.Label)
		fits(theme.MinText, railText, section.Status)
		fits(theme.TitleSize, paneText, section.Label)
		for _, line := range fonts.Wrap(theme.SummarySize, theme.SummaryWidth, section.Summary) {
			fits(theme.SummarySize, theme.SummaryWidth, line)
		}
		for _, item := range section.Planned {
			fits(theme.PlannedSize, paneText, item)
		}
		for _, group := range section.Groups {
			fits(theme.GroupLabelSize, theme.GroupWidth-2*theme.RowPadding, group.Label)
			if top := theme.GroupTop + len(group.Facts)*theme.FactPitch; top > theme.BodyBottom {
				t.Errorf("facts of %s end at %d, below %d", group.Label, top, theme.BodyBottom)
			}
			for _, fact := range group.Facts {
				fits(theme.MinText, theme.PaneRight-theme.FactsLeft, fact.Label)
				fits(theme.FactValueSize, theme.PaneRight-theme.FactsLeft, fact.Value)
			}
		}
		lines := len(fonts.Wrap(theme.SummarySize, theme.SummaryWidth, section.Summary))
		bottom := theme.SummaryY + (lines-1)*theme.SummaryLine + theme.PlannedGap - theme.SummaryLine + len(section.Planned)*theme.PlannedLine
		if bottom > theme.BodyBottom {
			t.Errorf("%s ends at %d, below %d", section.Label, bottom, theme.BodyBottom)
		}
	}
	header := fonts.Width(theme.DateSize, "Wednesday 30 September") + theme.DateGap + fonts.Width(theme.ClockSize, "23:59")
	if header > theme.ClockWidth {
		t.Errorf("the longest date and time are %d px wide, room for %d", header, theme.ClockWidth)
	}
	fits(theme.HeaderSize, theme.HeaderWidth, "Home"+theme.Separator+"Films and series")
}

func BenchmarkHomeFull(b *testing.B) {
	screen, frame := newFixture(b)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		screen.Draw(frame, View{Section: i % SectionCount}, fixtureTime)
	}
}

// A move along the rail repaints two rows and the section beside them.
func BenchmarkHomeRailMove(b *testing.B) {
	screen, frame := newFixture(b)
	screen.Draw(frame, View{}, fixtureTime)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		from, to := View{Section: i % 3}, View{Section: (i + 1) % 3}
		screen.Update(frame, from, to)
	}
}

// A move inside Settings repaints two rows and the facts.
func BenchmarkHomeGroupMove(b *testing.B) {
	screen, frame := newFixture(b)
	screen.Draw(frame, View{Section: Settings, InPane: true}, fixtureTime)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		from := View{Section: Settings, Group: i % 4, InPane: true}
		to := View{Section: Settings, Group: (i + 1) % 4, InPane: true}
		screen.Update(frame, from, to)
	}
}
