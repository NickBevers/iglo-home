package gamescene

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artcolors"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

var (
	start = time.Unix(1_700_000_000, 0)
	tv    = image.Rect(0, 0, theme.Width, theme.Height)
	paper = image.NewUniform(color.RGBA{255, 0, 255, 255})
	// The places of the text, the header and the pills of a page.
	texts = []image.Rectangle{image.Rect(0, 0, 944, 880), image.Rect(1469, 63, 1826, 125), image.Rect(1530, 713, 1827, 765)}
)

const shelf = 787

// play is a stage with a page that covers its text areas with one colour.
type play struct {
	*Stage
	dst     *image.RGBA
	now     time.Time
	shelf   int
	covered []image.Rectangle
	bare    bool // the page draws nothing over the scene
}

func newPlay(look Look, animated bool) *play {
	p := &play{Stage: NewStage(&Stills{}), dst: image.NewRGBA(tv), now: start, shelf: shelf, covered: texts}
	p.Layout(shelf, texts)
	p.Select(look, p.now, animated)
	p.page(p.dst)
	return p
}

func (p *play) page(dst *image.RGBA) {
	p.Paint(dst, dst.Rect)
	if p.bare {
		return
	}
	for _, area := range p.covered {
		draw.Draw(dst, area, paper, image.Point{}, draw.Src)
	}
	draw.Draw(dst, image.Rect(0, p.shelf, theme.Width, theme.Height), paper, image.Point{}, draw.Src)
}

func (p *play) layout(shelf int, covered []image.Rectangle) {
	p.shelf, p.covered = shelf, covered
	p.Layout(shelf, covered)
	p.page(p.dst)
}

// same compares what the ticks left on the screen with a paint of its own.
func (p *play) same(t *testing.T, when string) {
	t.Helper()
	again := image.NewRGBA(tv)
	if p.page(again); !bytes.Equal(again.Pix, p.dst.Pix) {
		t.Errorf("%s: the screen differs from a full paint in %d pixels", when, strays(again, p.dst, nil))
	}
}

func (p *play) tick() ([]image.Rectangle, bool) {
	frame := theme.EventFrame
	if p.Waiting() {
		frame = theme.GameChangeFrame
	}
	p.now = p.now.Add(frame)
	return p.Tick(p.dst, p.now)
}

func pixels(regions []image.Rectangle) (sum int) {
	for _, r := range regions {
		sum += r.Dx() * r.Dy()
	}
	return sum
}

// strays counts the pixels that changed outside the regions.
func strays(before, after *image.RGBA, regions []image.Rectangle) (count int) {
	for y := range theme.Height {
		a, b := before.Pix[y*before.Stride:][:before.Stride], after.Pix[y*after.Stride:][:after.Stride]
		if bytes.Equal(a, b) {
			continue
		}
		for x := range theme.Width {
			if [4]byte(a[4*x:]) == [4]byte(b[4*x:]) {
				continue
			}
			inside := false
			for _, r := range regions {
				inside = inside || image.Pt(x, y).In(r)
			}
			if !inside {
				count++
			}
		}
	}
	return count
}

func TestStillsAreStable(t *testing.T) {
	t.Parallel()
	seen := map[string]Look{}
	for place := range Places {
		for variant := range Variants {
			for frame := range frames {
				look := LookOf(place, frame)
				look.Variant = variant
				one, two := paintScene(look, nil), paintScene(look, nil)
				if !bytes.Equal(one.still.Pix, two.still.Pix) {
					t.Fatalf("%+v differs from itself", look)
				}
				if other, ok := seen[string(one.still.Pix)]; ok && place != Igloo {
					t.Errorf("place %d variant %d frame %d looks like %d %d %d", place, variant, frame, other.Place, other.Variant, other.Frame)
				}
				seen[string(one.still.Pix)] = look
			}
		}
	}
	if odd := (Look{Place: 99, Variant: 12, Frame: -1}).valid(); odd != (Look{Place: Igloo, Variant: Variants - 1}) {
		t.Error("a look that does not exist gives", odd)
	}
}

func TestTicksStayInTheirRegions(t *testing.T) {
	t.Parallel()
	for place := range Places {
		for frame := range frames {
			p := newPlay(LookOf(place, frame), true)
			before, again := image.NewRGBA(tv), image.NewRGBA(tv)
			var sum, most, moved, waiting, longest int
			const ticks = 150
			for n := range ticks {
				copy(before.Pix, p.dst.Pix)
				regions, page := p.tick()
				if page {
					t.Fatal("a new scene without a new selection")
				}
				if len(regions) > theme.GameRegions || pixels(regions) > theme.Width*theme.Height/30 {
					t.Fatalf("place %d frame %d draws %d pixels in %d regions", place, frame, pixels(regions), len(regions))
				}
				late := 0
				for i := range p.Stage.now.poses {
					if p.Stage.now.poses[i] != p.Stage.now.scene.movers[i].at(p.moment()) {
						late++
					}
				}
				waiting, longest = waiting+late, max(longest, late)
				if n%10 == 0 {
					if count := strays(before, p.dst, regions); count > 0 {
						t.Fatalf("place %d frame %d changes %d pixels outside its regions", place, frame, count)
					}
				}
				if len(regions) > 0 {
					moved++
				}
				sum, most = sum+pixels(regions), max(most, pixels(regions))
			}
			p.page(again)
			if !bytes.Equal(again.Pix, p.dst.Pix) {
				t.Errorf("place %d frame %d: ticks end in another picture than a full paint", place, frame)
			}
			if moved < ticks/4 {
				t.Errorf("place %d frame %d moved in %d of %d ticks", place, frame, moved, ticks)
			}
			t.Logf("place %d frame %d: %d pixels a tick, %.2f percent, highest %.2f, of %d parts %.1f wait, highest %d", place, frame, sum/ticks,
				100*float64(sum/ticks)/(theme.Width*theme.Height), 100*float64(most)/(theme.Width*theme.Height), len(p.Stage.now.poses), float64(waiting)/ticks, longest)
		}
	}
}

func TestMoversDrawInsideTheirBox(t *testing.T) {
	t.Parallel()
	flags := new([width * height]uint8)
	veil := new([width * height]uint8)
	for i := range flags {
		flags[i], veil[i] = open|fresh, 255
	}
	for place := range Places {
		for i, m := range places[place].move(&places[place].scene.Inks) {
			for ms := 0.0; ms < 30_000; ms += 1370 {
				at := m.at(ms)
				dst := image.NewRGBA(screen(at.box.Inset(-3)).Intersect(tv))
				before := image.NewRGBA(dst.Rect)
				m.draw(&pen{dst: dst, clip: dst.Rect, flags: flags, want: open | fresh, veil: veil}, at)
				area := screen(at.box)
				for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y++ {
					for x := dst.Rect.Min.X; x < dst.Rect.Max.X; x++ {
						if !image.Pt(x, y).In(area) && dst.RGBAAt(x, y) != before.RGBAAt(x, y) {
							t.Fatalf("place %d mover %d kind %d draws at %d,%d outside %v", place, i, m.kind, x/scale, y/scale, at.box)
						}
					}
				}
			}
		}
	}
}

func TestChangeOfScene(t *testing.T) {
	from, to := LookOf(Canyon, Page), LookOf(Bridge, Page)
	p := newPlay(from, true)
	p.Stills.Get(to)
	if p.Select(to, p.now, true) {
		t.Fatal("the scene did not wait for the selection to rest")
	}
	for page := false; !page; {
		_, page = p.tick()
		if rested := p.now.Sub(start); page != (rested >= theme.GameRest) {
			t.Fatalf("after %v: new page %v", rested, page)
		}
	}
	p.page(p.dst)
	began := p.now
	before, again := image.NewRGBA(tv), image.NewRGBA(tv)
	var most int
	var longest time.Duration
	for p.Changing() {
		copy(before.Pix, p.dst.Pix)
		from := time.Now()
		regions, page := p.tick()
		longest, most = max(longest, time.Since(from)), max(most, pixels(regions))
		if page || len(regions) > theme.GameRegions || 16*pixels(regions) > theme.Width*theme.Height {
			t.Fatalf("a step of the change has %d pixels in %d regions", pixels(regions), len(regions))
		}
		if count := strays(before, p.dst, regions); count > 0 {
			t.Fatalf("a step changes %d pixels outside its regions", count)
		}
		if p.page(again); !bytes.Equal(again.Pix, p.dst.Pix) {
			t.Fatal("a paint during the change gives another picture")
		}
	}
	if took := p.now.Sub(began); took != theme.GameChange {
		t.Error("the change took", took)
	}
	t.Logf("busiest tick: %d pixels, %v", most, longest)
	still := p.now
	for range 5 {
		p.tick()
	}
	fresh := newPlay(to, true)
	fresh.elapsed = p.elapsed
	fresh.now, fresh.Stage.last = still, still
	fresh.Stage.now.show(fresh.Stage.now.scene, fresh.moment())
	// Postponed parts may still show their last pose, so compare the still only.
	p.Stage.now.poses, fresh.Stage.now.poses = nil, nil
	p.page(p.dst)
	fresh.page(fresh.dst)
	if !bytes.Equal(p.dst.Pix, fresh.dst.Pix) {
		t.Error("the change did not end in the new scene")
	}
}

func TestHeldKeyStartsNoChange(t *testing.T) {
	p := newPlay(LookOf(Windmill, Page), true)
	for i := range 40 {
		p.Select(LookOf(Place(i)%Places, Page), p.now, true)
		if _, page := p.tick(); page {
			t.Fatal("a change began while the selection moved")
		}
	}
}

func TestSelectionDuringAChange(t *testing.T) {
	p := newPlay(LookOf(Windmill, Page), true)
	looks := []Look{LookOf(Harbour, Page), LookOf(Igloo, Grid), LookOf(Peaks, Page)}
	for _, look := range looks {
		p.Stills.Get(look)
		p.Select(look, p.now, true)
		for range 5 {
			if _, page := p.tick(); page {
				p.page(p.dst)
			}
		}
	}
	for range 60 {
		if _, page := p.tick(); page {
			p.page(p.dst)
		}
	}
	if p.Changing() || p.Stage.now.scene.look != looks[2] {
		t.Error("the stage did not settle on the last selection")
	}
}

// A new selection takes over from a change that did not end. The scene with most
// of the screen stays behind the new one.
func TestNewSelectionTakesOver(t *testing.T) {
	from, to, other := LookOf(Windmill, Page), LookOf(Harbour, Page), LookOf(Peaks, Page)
	for steps := range int(theme.GameChange / theme.GameChangeFrame) {
		for _, next := range []Look{other, from} {
			p := startChange(t, from, to)
			for range steps {
				p.tick()
			}
			// What a viewer sees most of counts, not how many runs have landed.
			behind, shown, all := from, 0, 0
			for _, flag := range p.flags {
				if flag&open != 0 {
					all++
					shown += int(flag&fresh) / int(fresh)
				}
			}
			if 2*shown >= all {
				behind = to
			}
			p.Stills.Get(next)
			last := p.now
			p.Select(next, last, true)
			for ticks := 0; p.Waiting(); ticks++ {
				if ticks > 20 {
					t.Fatalf("after %d steps the new scene does not come", steps)
				}
				_, page := p.tick()
				if page {
					p.page(p.dst)
					if p.Changing() && p.Stage.old.scene.look != behind || p.Stage.now.scene.look != next || !p.Changing() && behind != next {
						t.Fatalf("after %d steps the wrong scene stays", steps)
					}
				}
				if !p.Changing() && p.Stage.now.scene.look != next {
					t.Fatalf("after %d steps the old target ends first", steps)
				}
				p.same(t, "during the second change")
			}
			if took := p.now.Sub(last); took > 450*time.Millisecond {
				t.Errorf("after %d steps the new scene took %v", steps, took)
			}
		}
	}
	// Back to the scene that comes in: the change goes on.
	p := startChange(t, from, to)
	p.tick()
	p.Select(other, p.now, true)
	p.Select(to, p.now, true)
	for p.Changing() {
		if _, page := p.tick(); page {
			t.Fatal("the same change began again")
		}
	}
	p.same(t, "after a tap there and back")
}

// Late ticks do not make the change longer than their own delay.
func TestLateTicksEndInTime(t *testing.T) {
	p := startChange(t, LookOf(Windmill, Page), LookOf(Bridge, Grid))
	for range 3 {
		if !p.Changing() {
			t.Fatal("the change ended early")
		}
		p.now = p.now.Add(140 * time.Millisecond)
		if regions, _ := p.Tick(p.dst, p.now); len(regions) > theme.GameRegions {
			t.Fatal("too many regions", len(regions))
		}
		p.same(t, "after a late tick")
	}
	if p.Changing() {
		t.Error("the change waits for more ticks")
	}
}

func TestWithoutAnimation(t *testing.T) {
	p := newPlay(LookOf(Canyon, Page), false)
	first := bytes.Clone(p.dst.Pix)
	for range 20 {
		if regions, page := p.tick(); len(regions) > 0 || page {
			t.Fatal("something moved")
		}
	}
	look := LookOf(Peaks, Page)
	if !p.Select(look, p.now, false) || p.Changing() || p.Stage.now.scene.look != look {
		t.Fatal("the scene did not switch at once")
	}
	p.Select(LookOf(Canyon, Page), p.now.Add(time.Hour), false)
	if p.page(p.dst); !bytes.Equal(first, p.dst.Pix) {
		t.Error("the same scene stands in another way")
	}
}

func TestTicksNeedNoMemory(t *testing.T) {
	for place := range Places {
		p := newPlay(LookOf(place, Page), true)
		p.tick()
		if n := testing.AllocsPerRun(100, func() { p.tick() }); n > 0 {
			t.Errorf("place %d: %v allocations a tick", place, n)
		}
	}
	p := newPlay(LookOf(Canyon, Page), true)
	p.want = LookOf(Harbour, Page)
	p.begin(p.Stills.Get(p.want))
	if n := testing.AllocsPerRun(5, func() { p.tick() }); n > 0 || !p.Changing() {
		t.Errorf("%v allocations in a step of the change", n)
	}
}

func TestStillsBesideThePage(t *testing.T) {
	stills := &Stills{}
	var last Look
	for i := range 60 {
		last = LookOf(Place(i)%Places, Page)
		last.Variant = i % Variants
		stills.Request(last)
		stills.Request(last)
		if i%7 == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	stills.work.Wait()
	if stills.Ready(last) == nil {
		t.Error("the last request has no still")
	}
	next := LookOf(Peaks, Grid)
	stills.Request(next)
	stills.Cancel()
	stills.work.Wait()
	stop := new(atomic.Bool)
	stop.Store(true)
	if paintScene(next, stop) != nil {
		t.Error("a stopped painter gave a scene")
	}
	stills.Request(next)
	stills.work.Wait()
	if stills.Ready(next) == nil {
		t.Error("a request after a cancel has no still")
	}
}

func TestChangeWaitsForItsStill(t *testing.T) {
	p, look := newPlay(LookOf(Windmill, Page), true), LookOf(Igloo, Page)
	p.Select(look, p.now, true)
	for range 50 {
		if _, page := p.tick(); page {
			if p.Stage.now.scene.look != look || p.now.Sub(start) < theme.GameRest {
				t.Error("the change began too early")
			}
			return
		}
		p.Stills.work.Wait()
	}
	t.Error("the change never began")
}

func TestStageHasRoomForEveryScene(t *testing.T) {
	for place := range Places {
		if n := len(places[place].move(&places[place].scene.Inks)); n > maxParts {
			t.Errorf("place %d has %d moving parts", place, n)
		}
	}
}

func TestCacheIsBounded(t *testing.T) {
	stills, looks := &Stills{}, []Look{}
	for i := range theme.GameStills + 5 {
		look := LookOf(Peaks, Page)
		look.Palette[sun].R = uint8(i)
		looks = append(looks, look)
		stills.Get(look)
		stills.Get(looks[0])
	}
	if len(stills.recent) != theme.GameStills {
		t.Error("the cache holds", len(stills.recent))
	}
	if stills.Ready(looks[0]) == nil || stills.Ready(looks[1]) != nil {
		t.Error("the cache does not drop the scene that waited longest")
	}
}

// lightness of a channel, as in WCAG 2.
var lightness = func() (all [256]float64) {
	for i := range all {
		if c := float64(i) / 255; c > .04045 {
			all[i] = math.Pow((c+.055)/1.055, 2.4)
		} else {
			all[i] = c / 12.92
		}
	}
	return all
}()

func contrast(a, b color.RGBA) float64 {
	light := func(c color.RGBA) float64 {
		return .2126*lightness[c.R] + .7152*lightness[c.G] + .0722*lightness[c.B] + .05
	}
	x, y := light(a), light(b)
	return max(x, y) / min(x, y)
}

func worst(still *image.RGBA, ink color.RGBA, area image.Rectangle) float64 {
	low := math.Inf(1)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			low = min(low, contrast(ink, still.RGBAAt(x, y)))
		}
	}
	return low
}

// headerBoxes are the canvas pixels under the long dates and under the clock,
// found by drawing them.
func headerBoxes(t *testing.T) (date, clock image.Rectangle) {
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, now := range []time.Time{time.Date(2026, 9, 30, 20, 48, 0, 0, time.UTC), time.Date(2026, 12, 30, 0, 8, 0, 0, time.UTC), time.Date(2027, 1, 14, 11, 11, 0, 0, time.UTC)} {
		dst := image.NewRGBA(tv)
		topbar.WriteSectionTime(dst, fonts, now)
		for y := range 200 {
			for x := 900; x < theme.Width; x++ {
				if dst.RGBAAt(x, y).A == 0 {
					continue
				}
				if spot := image.Rect(x, y, x+1, y+1); x < theme.SectionHomeLeft {
					date = date.Union(spot)
				} else {
					clock = clock.Union(spot)
				}
			}
		}
	}
	return outward(date), outward(clock)
}

func TestTextStaysReadable(t *testing.T) {
	t.Parallel()
	// The heading of the shelf stands lower than all body text.
	date, clock := headerBoxes(t)
	if date.Empty() || clock.Empty() {
		t.Fatal("no header text", date, clock)
	}
	path, all, body := image.Rect(24, date.Min.Y, 236, date.Max.Y), image.Rect(24, 40, 236, 190), image.Rect(24, 40, 236, 145)
	lowest := map[string]float64{}
	check := func(name string, look Look) {
		still := paintScene(look, nil).still
		mark := color.RGBA(look.Palette[accent])
		for _, row := range [...]struct {
			name string
			ink  color.RGBA
			area image.Rectangle
		}{{"title", theme.Text, all}, {"body", theme.EventMuted, body}, {"accent", mark, image.Rect(24, 40, 236, 50)},
			{"path", theme.Secondary, path}, {"date", theme.Secondary, date}, {"clock", theme.Text, clock}} {
			got := worst(still, row.ink, row.area)
			if low, ok := lowest[row.name]; !ok || got < low {
				lowest[row.name] = got
			}
			if got < 4.5 {
				t.Errorf("place %d frame %d variant %d %s: %s has contrast %.2f", look.Place, look.Frame, look.Variant, name, row.name, got)
			}
		}
		if got := contrast(theme.EventInk, mark); got < 7 {
			t.Errorf("place %d %s: a button has contrast %.1f", look.Place, name, got)
		}
	}
	const hues = 12
	for place := range Places {
		for frame := range frames {
			for variant := range Variants {
				look := LookOf(place, frame)
				look.Variant = variant
				check("console", look)
				for i := range hues {
					main := float64(i) / hues * 2 * math.Pi
					look.Palette = artcolors.Recolor(place.Scene(), artcolors.Hues{Main: main, Second: main + []float64{.5, 2, 3.1, 4.6, 1}[i%5]})
					check(fmt.Sprint("hue ", i), look)
				}
			}
		}
	}
	t.Logf("lowest contrast: %.3v, date %v, clock %v", lowest, date, clock)
}

// The text of a new selection stands on the old scene until its own begins.
func TestNewAccentOnTheOldScene(t *testing.T) {
	lowest := 21.0
	for old := range Places {
		still := paintScene(LookOf(old, Page), nil).still
		for next := range Places {
			ink := color.RGBA(LookOf(next, Page).Palette[theme.GameAccent])
			lowest = min(lowest, worst(still, ink, outward(image.Rect(theme.Left, theme.EventMetaY-theme.MinText, theme.Left+theme.EventTextWidth, theme.EventMetaY))))
		}
	}
	if lowest < 4.5 {
		t.Errorf("contrast %.3v", lowest)
	}
	t.Logf("lowest contrast: %.3v", lowest)
}

// startChange stops at the tick where the change begins.
func startChange(t *testing.T, from, to Look) *play {
	t.Helper()
	p := newPlay(from, true)
	p.Stills.Get(to)
	p.Select(to, p.now, true)
	for range 10 {
		if _, page := p.tick(); page {
			p.page(p.dst)
			return p
		}
	}
	t.Fatal("the change never began")
	return nil
}

func TestLayoutDuringAChange(t *testing.T) {
	t.Parallel()
	cover := append([]image.Rectangle{image.Rect(1500, 190, 1760, 480)}, texts...)
	for name, change := range map[string]func(p *play){
		"higher shelf": func(p *play) { p.layout(200, nil) },
		"lower shelf":  func(p *play) { p.layout(600, texts); p.tick(); p.layout(787, texts) },
		"new cover":    func(p *play) { p.layout(shelf, cover) },
		"cover goes":   func(p *play) { p.layout(shelf, cover); p.tick(); p.layout(shelf, texts) },
		"shelf at top": func(p *play) { p.layout(0, texts) },
	} {
		for _, after := range []int{0, 2, 5} {
			p := startChange(t, LookOf(Windmill, Page), LookOf(Canyon, Page))
			p.bare = true // cards leave gaps, so what lies under them counts too
			p.page(p.dst)
			for range after {
				p.tick()
			}
			change(p)
			p.same(t, name+" at once")
			for n := 1; p.Changing(); n++ {
				for _, region := range first(p.tick()) {
					if region.Empty() {
						t.Errorf("%s: an empty region", name)
					}
				}
				if n%2 == 0 {
					p.same(t, name+" during the change")
				}
				if t.Failed() {
					break
				}
			}
			p.same(t, name+" at the end")
			for range 20 {
				p.tick()
			}
			p.same(t, name+" later")
		}
	}
}

func first(regions []image.Rectangle, _ bool) []image.Rectangle { return regions }

func TestOddClock(t *testing.T) {
	t.Parallel()
	jumps := map[string]time.Duration{"a day back": -24 * time.Hour, "decades back": -290 * 365 * 24 * time.Hour, "a day on": 24 * time.Hour, "decades on": 290 * 365 * 24 * time.Hour}
	for name, jump := range jumps {
		p, to := newPlay(LookOf(Windmill, Page), true), LookOf(Canyon, Page)
		p.Stills.Get(to)
		p.Select(to, p.now, true)
		p.tick()
		p.now = p.now.Add(jump)
		began := false
		for range 10 {
			if _, page := p.tick(); page {
				p.page(p.dst)
				began = true
				break
			}
		}
		if !began {
			t.Errorf("%s: the waiting selection froze", name)
		}
		p = startChange(t, LookOf(Windmill, Page), to)
		p.tick()
		p.now = p.now.Add(jump)
		steps := 0
		for ; p.Changing() && steps < 60; steps++ {
			if regions, _ := p.tick(); len(regions) > theme.GameRegions {
				t.Fatal("too many regions", len(regions))
			}
		}
		if p.Changing() {
			t.Errorf("%s: the change froze", name)
		}
		p.same(t, name)
		for range 5 {
			p.tick()
		}
		if len(p.Stage.now.poses) == 0 || p.elapsed < 0 || p.elapsed > time.Minute {
			t.Errorf("%s: the movement stands at %v", name, p.elapsed)
		}
	}
}

func TestPaintClipsToTheScreen(t *testing.T) {
	t.Parallel()
	p := newPlay(LookOf(Canyon, Page), true)
	whole := image.NewRGBA(tv)
	p.Paint(whole, tv)
	big := image.NewRGBA(image.Rect(-50, -30, 2000, 1200))
	for _, r := range []image.Rectangle{image.Rect(1, 1, 1921, 1081), image.Rect(-7, -9, 300, 200), big.Rect, {}, image.Rect(5, 5, 5, 900), image.Rect(2000, 1100, 2100, 1200), image.Rect(3, 877, 1917, 899)} {
		for _, dst := range []*image.RGBA{image.NewRGBA(r), big.SubImage(r).(*image.RGBA)} {
			clear(big.Pix)
			p.Paint(dst, r)
			p.Paint(dst, image.Rect(-100, -100, 3000, 3000))
			for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y += 3 {
				for x := dst.Rect.Min.X; x < dst.Rect.Max.X; x += 3 {
					if want := whole.RGBAAt(x, y); dst.RGBAAt(x, y) != want {
						t.Fatalf("%v has %v at %d,%d, want %v", r, dst.RGBAAt(x, y), x, y, want)
					}
				}
			}
			for range 3 {
				p.now = p.now.Add(theme.EventFrame)
				p.Tick(dst, p.now)
			}
			p = newPlay(LookOf(Canyon, Page), true)
		}
	}
}

// brush is a painter that works until the test lets it go.
type brush struct {
	begun       chan Look
	free        chan bool
	busy, crowd atomic.Int32
}

func (b *brush) paint(look Look, stop *atomic.Bool) *Scene {
	b.crowd.Store(max(b.crowd.Load(), b.busy.Add(1)))
	defer b.busy.Add(-1)
	b.begun <- look
	<-b.free
	if stop != nil && stop.Load() {
		return nil
	}
	return &Scene{look: look}
}

func TestOnePainterKeepsTheNewestLook(t *testing.T) {
	b := &brush{begun: make(chan Look, 99), free: make(chan bool, 99)}
	stills := &Stills{paint: b.paint}
	look := func(i int) Look { l := LookOf(Peaks, Page); l.Palette[sun].R = uint8(i); return l }
	stills.Request(look(0))
	if <-b.begun != look(0) {
		t.Fatal("another look came first")
	}
	for i := 1; i <= 50; i++ {
		stills.Request(look(i))
	}
	time.Sleep(20 * time.Millisecond)
	if n := b.busy.Load(); n != 1 {
		t.Errorf("%d painters work side by side", n)
	}
	for range 60 {
		b.free <- true
	}
	stills.work.Wait()
	if n := len(b.begun); b.crowd.Load() != 1 || n != 1 || stills.Ready(look(50)) == nil || stills.Ready(look(0)) != nil {
		t.Errorf("at most %d painters, %d painted after the first, %d kept", b.crowd.Load(), n, len(stills.recent))
	}
}

func TestCacheHitStopsThePainter(t *testing.T) {
	b := &brush{begun: make(chan Look, 9), free: make(chan bool, 9)}
	stills, known, other := &Stills{paint: b.paint}, LookOf(Peaks, Page), LookOf(Bridge, Page)
	b.free <- true
	stills.Get(known)
	<-b.begun
	stills.Request(other)
	<-b.begun
	stills.Request(known)
	b.free <- true
	stills.work.Wait()
	if stills.Ready(other) != nil {
		t.Error("the painter went on after a hit")
	}
	stills.Request(other) // it can start again after a stop
	b.free <- true
	stills.work.Wait()
	if stills.Ready(other) == nil {
		t.Error("a stopped look never came back")
	}
}

func TestStoppedPainterTakesNoMemory(t *testing.T) {
	stop := new(atomic.Bool)
	stop.Store(true)
	look := LookOf(Peaks, Page)
	if n := testing.AllocsPerRun(5, func() { paintScene(look, stop) }); n > 0 {
		t.Errorf("%v allocations", n)
	}
}

// The first ticks of a scene and a whole change take no memory. Only asking
// for a new still does: the goroutine, its canvas and the scene.
func TestFirstTicksNeedNoMemory(t *testing.T) {
	stills := &Stills{}
	for place := range Places {
		stills.Get(LookOf(place, Page))
		stills.Get(LookOf(place, Grid))
	}
	dst := image.NewRGBA(tv)
	for _, frame := range []Frame{Page, Grid} {
		s := NewStage(stills)
		s.Layout(shelf, texts)
		now, place := start, Windmill
		s.Select(LookOf(place, frame), now, true)
		if n := testing.AllocsPerRun(1000, func() {
			now = now.Add(theme.EventFrame)
			if _, page := s.Tick(dst, now); page {
				s.Paint(dst, dst.Rect)
			} else if s.want == s.now.scene.look && !s.Changing() && s.turn%2 == 0 {
				place = (place + 1) % Places
				s.Select(LookOf(place, frame), now, true)
			}
		}); n > 0 {
			t.Errorf("frame %d: %v allocations a tick", frame, n)
		}
		var before, after runtime.MemStats
		s = NewStage(stills)
		s.Layout(shelf, texts)
		s.Select(LookOf(Bridge, frame), now, true)
		runtime.ReadMemStats(&before)
		for range 5 {
			now = now.Add(theme.EventFrame)
			s.Tick(dst, now)
		}
		s.Select(LookOf(Harbour, frame), now, true)
		for range 40 {
			now = now.Add(theme.EventFrame)
			s.Tick(dst, now)
		}
		runtime.ReadMemStats(&after)
		if n := after.Mallocs - before.Mallocs; n > 0 {
			t.Errorf("frame %d: the first ticks and a change take %d allocations", frame, n)
		}
	}
}

func TestIcons(t *testing.T) {
	var stencil Stencil
	seen := map[string]Icon{}
	for icon := range icons {
		dst := image.NewRGBA(image.Rect(0, 0, 120, 120))
		clip := image.Rect(0, 0, 120, 70)
		stencil.Draw(dst, clip, icon, image.Pt(60, 60), 104, Tilt, theme.Text, theme.GameIconMark)
		if other, ok := seen[string(dst.Pix)]; ok {
			t.Errorf("icon %d looks like %d", icon, other)
		}
		seen[string(dst.Pix)] = icon
		for y := 70; y < 120; y++ {
			for x := range 120 {
				if dst.RGBAAt(x, y).A > 0 {
					t.Fatalf("icon %d leaves its clip", icon)
				}
			}
		}
		if n := testing.AllocsPerRun(5, func() { stencil.Draw(dst, clip, icon, image.Pt(60, 60), 104, Tilt, theme.Text, theme.GameIconMark) }); n > 0 {
			t.Errorf("icon %d takes %v allocations", icon, n)
		}
	}
}

func TestConsolesHaveTheirOwnPlace(t *testing.T) {
	for system, want := range map[string]struct {
		place Place
		icon  Icon
	}{"gb": {Windmill, GameBoyIcon}, "gbc": {Canyon, ColorIcon}, "gba": {Waterfall, AdvanceIcon}, "n64": {Peaks, Nintendo64Icon}, "gc": {Harbour, GameCubeIcon},
		"nds": {Bridge, DSIcon}, "snes": {Terraces, SuperNintendoIcon}, "nes": {Skyline, NintendoIcon}, "fds": {Lanterns, DiskIcon}, "3ds": {Theatre, FoldIcon}, "else": {Igloo, AppsIcon}, "": {Igloo, AppsIcon}} {
		if place := PlaceOf(system); place != want.place || place.Icon() != want.icon {
			t.Errorf("%q has place %d and icon %d", system, place, place.Icon())
		}
	}
	if Ridge.Icon() != AppsIcon {
		t.Error("the Wolf apps have icon", Ridge.Icon())
	}
}

// Herons and the train take small steps, and start again where nobody sees it.
func TestTravellersNeverJump(t *testing.T) {
	seen := map[kind]bool{}
	for place := range Places {
		for i, m := range places[place].move(&places[place].scene.Inks) {
			if m.kind != heron && m.kind != train {
				continue
			}
			last, starts := m.at(0), 0
			for ms := 0.0; ms < 80_000; ms += 40 {
				next := m.at(ms)
				if next.x < last.x {
					starts++
					if last.box.Min.X < width || next.box.Max.X > theme.GameTextEnd {
						t.Errorf("place %d mover %d goes from %v to %v", place, i, last.box, next.box)
					}
				} else if next.x > last.x+1 {
					t.Errorf("place %d mover %d jumps from %d to %d", place, i, last.x, next.x)
				}
				last = next
			}
			if box := m.at(float64(theme.GameStillAt.Milliseconds())).box; starts == 0 || box.Min.X < theme.GameTextEnd || box.Max.X > width {
				t.Errorf("place %d mover %d starts again %d times and stands at %v without animation", place, i, starts, box)
			}
			seen[m.kind] = true
		}
	}
	if len(seen) != 2 {
		t.Error("travellers seen:", seen)
	}
}

func BenchmarkStill(b *testing.B) {
	for place := range Places {
		b.Run(string(rune('0'+place)), func(b *testing.B) {
			for b.Loop() {
				paintScene(LookOf(place, Page), nil)
			}
		})
	}
}

func BenchmarkTick(b *testing.B) {
	for place := range Places {
		b.Run(string(rune('0'+place)), func(b *testing.B) {
			p, sum := newPlay(LookOf(place, Page), true), 0
			for b.Loop() {
				regions, _ := p.tick()
				sum += pixels(regions)
			}
			b.ReportMetric(float64(sum)/float64(b.N), "px/op")
		})
	}
}

func BenchmarkChange(b *testing.B) {
	p, sum, steps := newPlay(LookOf(Canyon, Page), true), 0, 0
	next := [2]*Scene{p.Stills.Get(LookOf(Harbour, Page)), p.Stills.Get(LookOf(Canyon, Page))}
	for b.Loop() {
		if !p.Changing() {
			p.begin(next[steps%2])
			steps++
		}
		regions, _ := p.tick()
		sum += pixels(regions)
	}
	b.ReportMetric(float64(sum)/float64(b.N), "px/op")
}

func BenchmarkPage(b *testing.B) {
	p := newPlay(LookOf(Waterfall, Page), true)
	for b.Loop() {
		p.Paint(p.dst, p.dst.Rect)
	}
}
