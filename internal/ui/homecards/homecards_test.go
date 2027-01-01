package homecards

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
)

var start = time.Date(2026, 12, 10, 20, 42, 0, 0, time.UTC)

func newScreen(t *testing.T) *Screen {
	t.Helper()
	sections := home.Sections(home.Build{})
	for i := range home.Settings {
		sections[i].Ready, sections[i].Status = true, "Ready"
	}
	screen, err := New(sections)
	if err != nil {
		t.Fatal(err)
	}
	return screen
}

func art(ink color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, theme.HomeTileWidth, theme.HomeTileHeight))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []uint8{ink.R, ink.G, ink.B, 255})
	}
	return img
}

func titles(n int) (all []Resume) {
	for i := range n {
		all = append(all, Resume{ID: string(rune('a' + i)), Title: "The Lantern Keeper", Detail: "Season 2, episode 4",
			Meta: "Season 2, episode 4", Left: "24 minutes left", Progress: .4, Artwork: art(theme.MusicRaised)})
	}
	return all
}

type state struct {
	content Content
	focus   int
}

// What Update leaves on the screen must be what Draw would paint.
func TestUpdateMatchesAFullDraw(t *testing.T) {
	track := Music{Title: "Paper Boats", Artist: "Nora Vale"}
	full := Content{Library: Connected, Resume: titles(5)}
	playing := full
	playing.Music = track
	paused := playing
	paused.Music.Paused = true
	late := full
	late.Resume = titles(5)
	late.Resume[2].Artwork = nil
	one := Content{Library: Connected, Resume: titles(1)}
	empty := Content{Library: Connected}
	loading := Content{Library: Loading}
	offline := Content{Library: Disconnected}
	states := []state{
		{loading, home.Films}, {full, FirstResume}, {full, FirstResume + 4}, {full, home.Music},
		{playing, home.Music}, {playing, NowPlaying}, {paused, NowPlaying}, {full, home.Music},
		{full, FirstResume + 2}, {late, FirstResume + 2}, {one, FirstResume}, {empty, FirstResume},
		{empty, home.Films}, {offline, FirstResume}, {offline, home.Settings},
		{Content{}, home.Films}, {Content{Library: SignIn, Service: "Iglo Video"}, FirstResume}, {full, home.Games},
	}
	// The second screen runs beside the first, so its scene has the same pose.
	screen, other := newScreen(t), newScreen(t)
	frame, want := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	spare := image.NewRGBA(display.Bounds())
	visible := image.NewRGBA(display.Bounds())
	now := start
	screen.Draw(frame, states[0].content, states[0].focus, now, true)
	other.Draw(spare, states[0].content, states[0].focus, now, true)
	copy(visible.Pix, frame.Pix)
	present := func(regions []image.Rectangle) {
		for _, r := range regions {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				from, to := frame.PixOffset(r.Min.X, y), frame.PixOffset(r.Max.X, y)
				copy(visible.Pix[from:to], frame.Pix[from:to])
			}
		}
	}
	for i, next := range states[1:] {
		for range 20 {
			now = now.Add(theme.EventFrame)
			present(screen.Advance(frame, now))
			other.Advance(spare, now)
		}
		present(screen.Update(frame, next.content, next.focus))
		if i%3 == 0 {
			now = now.Add(time.Minute)
			present([]image.Rectangle{screen.DrawClock(frame, now)})
		}
		other.Draw(want, next.content, next.focus, now, true)
		if n := differing(visible, want); n > 0 {
			t.Errorf("state %d differs from a full draw in %d pixels", i+1, n)
		}
	}
}

func differing(a, b *image.RGBA) (count int) {
	for i := 0; i < len(a.Pix); i += 4 {
		if !bytes.Equal(a.Pix[i:i+4], b.Pix[i:i+4]) {
			count++
		}
	}
	return count
}

func TestLongTextsStayInTheirPlace(t *testing.T) {
	long := strings.Repeat("Wonderful ", 30) + strings.Repeat("W", 80)
	short := Content{Library: Connected, Resume: titles(5), Music: Music{Title: "a", Artist: "b"}}
	wide := Content{Library: Connected, Resume: titles(5), Music: Music{Title: long, Artist: long}}
	for i := range wide.Resume {
		wide.Resume[i] = Resume{Title: long, Detail: long, Meta: "Film", Left: long}
		short.Resume[i] = Resume{Title: "a", Detail: "a", Meta: "Film", Left: "a"}
	}
	screen := newScreen(t)
	a, b := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
	for _, focus := range []int{NowPlaying, FirstResume} {
		screen.Draw(a, short, focus, start, false)
		screen.Draw(b, wide, focus, start, false)
		areas := []image.Rectangle{buttonsArea.Intersect(image.Rect(0, 0, theme.Right, theme.Height)), heroArea}
		for i := range theme.DashboardTiles {
			area := place(i)
			area.Max.Y = theme.HomeTileBottom
			areas = append(areas, area)
		}
		for y := range display.Bounds().Dy() {
		pixel:
			for x := range display.Bounds().Dx() {
				if a.RGBAAt(x, y) == b.RGBAAt(x, y) {
					continue
				}
				for _, area := range areas {
					if image.Pt(x, y).In(area) {
						continue pixel
					}
				}
				t.Fatalf("focus %d: long text reached %d,%d", focus, x, y)
			}
		}
	}
}

func TestOpenNeedsSomethingToOpen(t *testing.T) {
	screen := newScreen(t)
	screen.sections[home.Games].Ready = false
	for focus, want := range map[int]string{home.Games: "", home.Music: "Open", home.Settings: "Open"} {
		p := screen.page(Content{}, focus)
		if p.large.action != want || len(p.keys) != 1+min(1, len(want)) {
			t.Errorf("section %d offers %q with %v", focus, p.large.action, p.keys)
		}
	}
}

func TestLongTitleStaysUnderTheLineAbove(t *testing.T) {
	screen := newScreen(t)
	size, lead, lines := screen.kit.Title("The Ångström Chronicle of the Last Lantern Keepers", theme.HomeTitles, 2)
	if len(lines) != 2 {
		t.Fatal(lines)
	}
	frames := [2]*image.RGBA{}
	for i := range frames {
		frames[i] = image.NewRGBA(display.Bounds())
	}
	screen.kit.Bold.Draw(frames[0], image.Pt(theme.Left, theme.HomeTitleY-lead), size, theme.Text, lines[0])
	screen.kit.Meta(frames[1], image.Pt(theme.Left, theme.HomeMetaY), theme.Text, "Season 2, episode 4")
	for i := 3; i < len(frames[0].Pix); i += 4 {
		if frames[0].Pix[i] != 0 && frames[1].Pix[i] != 0 {
			t.Fatal("the title touches the line above")
		}
	}
}

func TestOnlyAnimationMovesTheScene(t *testing.T) {
	for _, animated := range []bool{true, false} {
		screen := newScreen(t)
		frame, before := image.NewRGBA(display.Bounds()), image.NewRGBA(display.Bounds())
		screen.Draw(frame, Content{}, home.Films, start, animated)
		copy(before.Pix, frame.Pix)
		for i := range 40 {
			screen.Advance(frame, start.Add(time.Duration(i+1)*theme.EventFrame))
		}
		if moved := differing(before, frame) > 0; moved != animated {
			t.Errorf("animation %v, moved %v", animated, moved)
		}
	}
}
