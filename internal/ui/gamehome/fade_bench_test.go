package gamehome

import (
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// BenchmarkFadeFrame is one frame between two consoles, copied out as to a display.
func BenchmarkFadeFrame(b *testing.B) {
	s, dst := newScreen(b)
	shown := image.NewRGBA(tv)
	views := [2]View{testView(b).at(Consoles, 0), testView(b).at(Consoles, 1)}
	now, at := views[0].Now, 0
	s.Draw(dst, views[0])
	change := func() {
		before := views[at]
		at = 1 - at
		views[at].Now = now
		s.DrawChange(dst, before, views[at])
		for page := false; !page; {
			now = now.Add(theme.GameChangeFrame)
			_, page = s.Advance(dst, now)
			s.stage.Stills.Get(s.scene.Wanted())
		}
		s.Draw(dst, views[at])
		s.Advance(dst, now) // the first step also takes the new page in
	}
	change()
	b.ReportAllocs()
	for b.Loop() {
		if !s.stage.Changing() {
			b.StopTimer()
			change()
			b.StartTimer()
		}
		now = now.Add(theme.GameChangeFrame)
		regions, _ := s.Advance(dst, now)
		for _, area := range regions {
			draw.Draw(shown, area, dst, area.Min, draw.Src)
		}
	}
}

// BenchmarkFadeStart is the one frame that begins a fade to another console,
// apart from the page that draws itself: the copies of the screen and the
// sorting of its pixels.
func BenchmarkFadeStart(b *testing.B) {
	s, dst := newScreen(b)
	views := [2]View{testView(b).at(Consoles, 0), testView(b).at(Consoles, 1)}
	s.Draw(dst, views[0])
	for i := range views {
		s.stage.Stills.Get(views[i].look())
	}
	now, at := views[0].Now, 0
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		before := views[at]
		at = 1 - at
		views[at].Now = now
		s.DrawChange(dst, before, views[at])
		now = now.Add(time.Second)
		b.StartTimer()
		_, page := s.Advance(dst, now)
		b.StopTimer()
		if !page {
			b.Fatal("no fade began")
		}
		s.Draw(dst, views[at])
		b.StartTimer()
		s.stage.Stills.Settle(dst)
	}
}

// BenchmarkFadeStartBehind is the same for artwork that arrives late, where only
// the background waits.
func BenchmarkFadeStartBehind(b *testing.B) {
	s, dst := newScreen(b)
	view := testView(b).at(Consoles, 0)
	s.Draw(dst, view)
	other := view.at(Consoles, 1)
	looks := [2]gamescene.Look{view.look(), other.look()}
	s.stage.Stills.Request(looks[0])
	s.stage.Stills.Get(looks[1])
	at := 0
	b.ReportAllocs()
	for b.Loop() {
		at = 1 - at
		s.stage.Fade(dst, looks[at], view.Now, true, true, nil)
		b.StopTimer()
		s.stage.Paint(dst, dst.Rect)
		s.drawHero(dst, &view)
		b.StartTimer()
		s.stage.Stills.Settle(dst)
	}
}
