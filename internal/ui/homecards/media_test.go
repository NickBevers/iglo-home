package homecards

import (
	"bytes"
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/ui/home"
)

func TestMusicChangesPresentTheMovedShelf(t *testing.T) {
	screen, err := New(home.Sections(home.Build{}))
	if err != nil {
		t.Fatal(err)
	}
	withTrack := Content{
		Library: Connected,
		Music:   Music{Title: "First Light", Artist: "Mira Vale", Paused: true},
		Resume:  []Resume{{Title: "The Winter Trail"}},
	}
	withoutTrack := withTrack
	withoutTrack.Music = Music{}
	for _, change := range []struct{ before, after Content }{
		{withTrack, withoutTrack},
		{withoutTrack, withTrack},
		{withoutTrack, withoutTrack},
	} {
		frame, visible, expected := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
		now := time.Unix(0, 0)
		screen.Draw(frame, change.before, FirstResume, now, 0)
		draw.Draw(visible, visible.Bounds(), frame, image.Point{}, draw.Src)
		for _, region := range screen.DrawMusicChange(frame, change.after, FirstResume, change.before.Music.Title != "") {
			draw.Draw(visible, region, frame, region.Min, draw.Src)
		}
		screen.Draw(expected, change.after, FirstResume, now, 0)
		if !bytes.Equal(visible.Pix, expected.Pix) {
			t.Fatalf("the shelf left behind part of its previous frame after music changed from %q to %q",
				change.before.Music.Title, change.after.Music.Title)
		}
	}
}
