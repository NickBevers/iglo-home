package settingsgear_test

import (
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/settingsgear"
)

func TestSectionClocksAlignWithSettingsGear(t *testing.T) {
	browserScreen, err := browser.New()
	if err != nil {
		t.Fatal(err)
	}
	gallery, err := filmgallery.New(&gamescene.Stills{})
	if err != nil {
		t.Fatal(err)
	}
	for name, draw := range map[string]func(*image.RGBA, time.Time) image.Rectangle{
		"browser": browserScreen.DrawTime,
		"gallery": gallery.DrawTime,
	} {
		t.Run(name, func(t *testing.T) {
			frame := image.NewRGBA(display.Bounds())
			clock := time.Date(2026, 12, 12, 8, 22, 0, 0, time.UTC)
			area := draw(frame, clock)
			gear := settingsgear.Bounds()
			first, last := area.Max.Y, area.Min.Y
			// Only the clock uses the main text color in this part of the header.
			for y := area.Min.Y; y < area.Max.Y; y++ {
				for x := theme.SectionHeaderRight - theme.FilmClockWidth; x < theme.SectionHeaderRight; x++ {
					if frame.RGBAAt(x, y) == theme.Text {
						first, last = min(first, y), max(last, y)
					}
				}
			}
			clockY := (first + last) / 2
			gearY := (gear.Min.Y + gear.Max.Y) / 2
			if first > last || clockY < gearY-2 || clockY > gearY+2 {
				t.Fatalf("clock ink spans %d–%d; gear center is %d", first, last, gearY)
			}
		})
	}
}
