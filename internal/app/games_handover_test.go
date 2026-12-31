package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"sync"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// tvDisplay has the two buffers of the real one: what another program covers,
// and the page that comes back.
type tvDisplay struct {
	*eventDisplay
	mu       sync.Mutex
	parked   *image.RGBA // what stays on screen
	hidden   *image.RGBA
	before   *image.RGBA // what was on screen just before
	returned *image.RGBA
	wrong    []string
}

func (d *tvDisplay) wrongly(what string) { d.wrong = append(d.wrong, what) }

func (d *tvDisplay) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	d.mu.Lock()
	if d.parked != nil {
		d.wrongly("drew without the screen")
	}
	d.mu.Unlock()
	return d.eventDisplay.Present(frame, regions...)
}

func (d *tvDisplay) ReleaseWithFrame(frame *image.RGBA) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.before = d.Snapshot(display.Bounds())
	d.hidden = d.Snapshot(display.Bounds())
	d.parked = image.NewRGBA(frame.Rect)
	copy(d.parked.Pix, frame.Pix)
	return nil
}

func (d *tvDisplay) UpdateReleasedFrame(*image.RGBA) {}

func (d *tvDisplay) PresentHidden(frame *image.RGBA, regions ...image.Rectangle) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.parked == nil {
		d.wrongly("wrote to a buffer on screen")
		return
	}
	for _, region := range regions {
		draw.Draw(d.hidden, region, frame, region.Min, draw.Src)
	}
}

func (d *tvDisplay) Acquire() error {
	d.mu.Lock()
	d.parked, d.returned = nil, d.hidden
	d.mu.Unlock()
	return d.catalogPaintDisplay.Present(d.returned)
}

func (d *tvDisplay) take(which **image.RGBA) *image.RGBA {
	d.mu.Lock()
	defer d.mu.Unlock()
	return *which
}

// The last picture is the page, whole and still. The page of the return is
// ready before the screen comes back, with the right time on it.
func TestHandoverLeavesNoGap(t *testing.T) {
	for name, tc := range map[string]struct {
		path []input.Kind
		row  bool
	}{"start": {}, "checkpoint": {path: []input.Kind{input.Right}, row: true}} {
		t.Run(name, func(t *testing.T) {
			skipFullMinute()
			f := testLive()
			g := testGames(t, f.extrasFixture)
			var tv *tvDisplay
			began, end := make(chan struct{}, 1), make(chan struct{})
			client, err := games.New(games.Options{Host: "wolf", Executable: "true", StreamHandoff: func(picture display.Picture, run func() error) error {
				return display.WithPicture(tv, picture, func() error {
					began <- struct{}{}
					<-end
					return run()
				})
			}})
			if err != nil {
				t.Fatal(err)
			}
			g.client, g.catalog = client, f
			r := startVisit(t, f, f.extrasFixture, visitOptions{animated: true, games: &g, wrap: func(d *eventDisplay) display.Display {
				tv = &tvDisplay{eventDisplay: d}
				return tv
			}})
			r.ok()
			r.startCard(inGame)
			r.rests()
			r.tap(tc.path...)
			if tc.row {
				r.ok()
				r.rests()
			}
			hold := make(chan struct{})
			f.set(func(s *liveState) { s.hold = hold })
			r.ok()
			<-began
			last, shown := tv.take(&tv.parked), tv.take(&tv.before)
			if !bytes.Equal(last.Pix, shown.Pix) {
				t.Error("the last picture is not the page on screen")
			}
			if !writtenOn(t, last, theme.EventMetaY, theme.GamePageCards, theme.Left+theme.EventNoteInset, theme.EventNote, "Save in the game before you stop.") {
				t.Error("the last picture does not tell to save")
			}
			r.clock.Add(int64(2 * 60e9)) // the game takes two minutes
			r.rests()
			end <- struct{}{}
			waitFor(t, "the return", func() bool { return tv.take(&tv.returned) != nil })
			r.rests()
			after := r.screen.Snapshot(display.Bounds())
			// Only the scene moves again, right of the text and below the clock.
			scene := image.Rect(theme.Left+theme.EventTextWidth, theme.EventMetaY-120, theme.Width, theme.EventCanvasHeight*theme.EventScale)
			if area := differs(tv.take(&tv.returned), after); !area.In(scene) {
				t.Error("the first picture of the return changes before the saves are read", area)
			}
			if tc.row {
				if !writtenOn(t, after, theme.GameListTop, theme.Height, theme.Left+theme.GameListTextLeft, theme.EventMuted, "Welcome back") {
					t.Error("no welcome on the row")
				}
			} else if !r.headed("Welcome back") || !r.detailed("Looking at your saves") {
				t.Error("no welcome")
			}
			// Nobody can choose from what is not there yet.
			r.ok()
			early := time.Now()
			r.rests()
			close(hold)
			r.rests()
			r.actions <- input.Action{Kind: input.OK, At: early} // read late
			r.rests()
			if tc.row {
				r.actions <- input.Action{Kind: input.Back}
			}
			r.startCard(inGame)
			launches := 0
			for len(r.calls) > 0 {
				launches++
				<-r.calls
			}
			if launches != 1 {
				t.Error("an OK on Welcome back started a game", launches)
			}
			tv.mu.Lock()
			if len(tv.wrong) > 0 {
				t.Error(tv.wrong)
			}
			tv.mu.Unlock()
			r.finishAll()
		})
	}
}

func writtenOn(t *testing.T, screen *image.RGBA, top, end, left int, ink color.RGBA, line string) bool {
	t.Helper()
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	return written(fonts, theme.MinText, screen, top, end, left, ink, line)
}

// differs is the area where two frames are not the same.
func differs(a, b *image.RGBA) (area image.Rectangle) {
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				area = area.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return area
}
