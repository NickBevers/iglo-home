package eventscene

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

var began = time.Date(2026, 12, 30, 20, 15, 0, 0, time.UTC)

func testView(step Step) View {
	return View{Section: "Games", Notice: "Notice", Now: began, Animated: true, State: State{
		Step: step, Game: "Pokémon Emerald", Title: "Aurora Ticket", Collect: "Ask at the harbor.", Start: began,
		Events: []Event{{ID: "mystic-ticket", Title: "Mystic Ticket"}, {ID: "aurora-ticket", Title: "Aurora Ticket"},
			{ID: "old-sea-map", Title: "Old Sea Map"}, {ID: "azure-flute", Title: "Azure Flute"}, {ID: "e", Title: "Gift"}},
	}}
}

func testFrames() map[string]View {
	return map[string]View{"browse": testView(Browse), "apply": testView(Applying), "meadow": emeraldView(Browse, 10),
		"cottage": emeraldView(Browse, 55), "apply a Pokémon": emeraldView(Applying, 10), "apply an egg": emeraldView(Applying, 55)}
}

func testScreen(t testing.TB) (*Screen, *image.RGBA) {
	t.Helper()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return s, image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
}

func TestEventsGetTheirScene(t *testing.T) {
	want := []struct {
		look look
		icon icon
	}{{mystic, starTicket}, {aurora, triangleTicket}, {seaMap, treasureMap}, {azure, flute}, {azure, gift}}
	for i, event := range testView(Browse).Events {
		if lookOf(event) != want[i].look || iconOf(event) != want[i].icon {
			t.Errorf("%s has look %d and icon %d", event.Title, lookOf(event), iconOf(event))
		}
	}
}

// A partial frame must end up the same as a full one, or old pixels stay.
func TestFramesMatchAFullDraw(t *testing.T) {
	for name, view := range testFrames() {
		t.Run(name, func(t *testing.T) {
			step := view.Step
			s, frame := testScreen(t)
			view.Confirmed = began.Add(time.Second)
			s.Draw(frame, view)
			shown := bytes.Clone(frame.Pix)
			full := image.NewRGBA(frame.Rect)
			for i := range 30 + theme.EventStarTurns {
				// Every star gets its turn at the last moment.
				if i < 30 {
					view.Now = view.Now.Add(80 * time.Millisecond)
				}
				damage := s.Advance(frame, view)
				if len(damage) > 8 {
					t.Fatal(len(damage), "regions make the web display send full frames")
				}
				for _, area := range damage {
					for y := area.Min.Y; y < area.Max.Y; y++ {
						at := frame.PixOffset(area.Min.X, y)
						copy(shown[at:at+4*area.Dx()], frame.Pix[at:])
					}
				}
			}
			s.Draw(full, view)
			area := full.Rect
			if step == Applying {
				// The scene behind the dialog stands still until a full draw.
				area = s.layout(view).box
			}
			for y := area.Min.Y; y < area.Max.Y; y++ {
				at := full.PixOffset(area.Min.X, y)
				if !bytes.Equal(shown[at:at+4*area.Dx()], full.Pix[at:at+4*area.Dx()]) {
					t.Fatal("the damage misses changed pixels in line", y)
				}
			}
		})
	}
}

func TestStillSceneHasNoMotion(t *testing.T) {
	s, frame := testScreen(t)
	view := testView(Browse)
	view.Animated = false
	s.Draw(frame, view)
	before := bytes.Clone(frame.Pix)
	view.Now = view.Now.Add(7 * time.Second)
	s.Advance(frame, view)
	if !bytes.Equal(before, frame.Pix) {
		t.Fatal("the scene moved")
	}
}

func TestProgressWaitsForTheServer(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []struct {
		name               string
		confirmed, now     time.Duration // zero means not confirmed
		still              bool
		stage, least, most int
		finished           bool
	}{
		{name: "start", most: 0},
		{name: "adding", now: 700 * ms, stage: 1, least: 23, most: 60},
		{name: "fast answer plays on", confirmed: 10 * ms, now: 1200 * ms, stage: 2, least: 62, most: 86},
		{name: "slow server", now: time.Minute, stage: 2, least: 87, most: 87},
		{name: "fast end", confirmed: 10 * ms, now: 2 * time.Second, stage: 3, least: 100, most: 100},
		{name: "fast finish", confirmed: 10 * ms, now: 2100 * ms, stage: 3, least: 100, most: 100, finished: true},
		{name: "slow end", confirmed: time.Minute, now: time.Minute + 300*ms, stage: 3, least: 100, most: 100},
		{name: "slow finish", confirmed: time.Minute, now: time.Minute + 450*ms, stage: 3, least: 100, most: 100, finished: true},
		{name: "still waits", still: true, now: time.Second, stage: 2, least: 87, most: 87},
		{name: "still steps", still: true, confirmed: 10 * ms, now: 100 * ms, stage: 1, least: 61, most: 61},
		{name: "still end", still: true, confirmed: 10 * ms, now: 300 * ms, stage: 3, least: 100, most: 100},
	} {
		state := State{Start: began}
		if tc.confirmed > 0 {
			state.Confirmed = began.Add(tc.confirmed)
		}
		stage, percent := state.progress(began.Add(tc.now), !tc.still)
		if stage != tc.stage || int(percent) < tc.least || int(percent) > tc.most {
			t.Errorf("%s: stage %d at %v", tc.name, stage, percent)
		}
		if finished := state.Finished(began.Add(tc.now), !tc.still); finished != tc.finished {
			t.Errorf("%s: finished %v", tc.name, finished)
		}
	}
}

// The lights stay clear of what drawEvent covers, so its text may not leave it.
func TestEventTextStaysCovered(t *testing.T) {
	s, _ := testScreen(t)
	for _, name := range []string{"Super II Shaq", "Ticket for a quiet ferry to the Shaq"} {
		view := testView(Browse)
		view.Events = []Event{{Title: name, Detail: strings.Repeat(name+" ", 4)}}
		frame := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
		covered := s.drawEvent(frame, view, view.Events[0])
		for i := 3; i < len(frame.Pix); i += 4 {
			at := image.Pt(i%frame.Stride/4, i/frame.Stride)
			if frame.Pix[i] != 0 && !at.In(covered[0]) && !at.In(covered[1]) {
				t.Errorf("%q paints at %v, outside %v", name, at, covered[0])
				break
			}
		}
	}
}

func TestLongTextsFit(t *testing.T) {
	s, frame := testScreen(t)
	for _, name := range []string{"Gift", strings.Repeat("Long name ", 6), strings.Repeat("W", 60), strings.Repeat("WWWW WWWW ", 6)} {
		size, _, lines := s.hero.Title(name, theme.EventTitleSizes, 2)
		if len(lines) > 2 {
			t.Errorf("%q takes %d lines", name, len(lines))
		}
		for _, line := range lines {
			if width := s.bold.Width(size, line); width > theme.EventTextWidth {
				t.Errorf("%q is %d wide", line, width)
			}
		}
		for count := 1; count <= 6; count++ {
			view := testView(Browse)
			view.Game, view.Notice, view.Events = name, name, nil
			for range count {
				view.Events = append(view.Events, Event{Title: name, Detail: name + name[:min(20, len(name))]})
			}
			for view.Selected = range count {
				covered := s.drawEvent(frame, view, view.Events[view.Selected])
				if bottom := covered[0].Max.Y; bottom > theme.EventShelfY-theme.BrowserLabelSize {
					t.Errorf("%q: the button ends at %d, in the shelf", name, bottom)
				}
				cards := s.drawShelf(frame, view)
				if last := cards[len(cards)-1]; last.Max.X > theme.Right || last.Dx() != theme.EventCardWidth {
					t.Errorf("%d events: the last card is at %v", count, last)
				}
			}
		}
	}
}

// The limits of the event contract: four changes of 100, 120 for where to
// collect and 60 for the title.
func reviewOf(char string, words func(n int) string) View {
	view := testView(Review)
	fill := func(n int) string { return strings.ReplaceAll(words(n), "x", char) }
	view.Notice, view.Title, view.Collect = "", fill(60), fill(120)
	view.Lines = []string{fill(100), fill(100), fill(100), fill(100)}
	view.Buttons = []string{"Cancel", "Add to event save"}
	return view
}

func TestWidestReviewIsReadable(t *testing.T) {
	s, _ := testScreen(t)
	shapes := map[string]func(int) string{
		"one word": func(n int) string { return strings.Repeat("x", n) },
		"words":    func(n int) string { return strings.Repeat("xxxxxx ", n)[:n-1] + "x" },
		// Short and long words in turn leave the most lines half empty.
		"uneven": func(n int) string { return strings.Repeat("x "+strings.Repeat("x", 48)+" ", 3)[:n-1] + "x" },
	}
	for name, shape := range shapes {
		for _, char := range []string{"W", "漢", "Œ", "i"} {
			view := reviewOf(char, shape)
			plan := s.layout(view)
			if !plan.fits || !plan.box.In(image.Rect(theme.Left, theme.SafeY, theme.Right, theme.Bottom)) {
				t.Errorf("%s of %s: fits %v in %v", name, char, plan.fits, plan.box)
				continue
			}
			// Every line must end inside the drawable area.
			body := plan.box.Inset(theme.EventDialogPad)
			body.Max.Y -= theme.EventDialogButtonH + theme.EventDialogGap
			clipped := image.NewRGBA(image.Rect(0, 0, theme.Width, theme.Height))
			y := body.Min.Y
			for _, b := range plan.blocks {
				if b.draw != nil {
					b.draw(clipped, image.Rect(body.Min.X, y, body.Max.X, y+b.height))
				}
				y += b.height
			}
			if y > body.Max.Y {
				t.Errorf("%s of %s: text ends at %d, room to %d", name, char, y, body.Max.Y)
			}
			for y := range theme.Height {
				for x := range theme.Width {
					if clipped.RGBAAt(x, y).A != 0 && !image.Pt(x, y).In(body) {
						t.Fatalf("%s of %s: ink at %d,%d outside %v", name, char, x, y, body)
					}
				}
			}
		}
	}
	// Only a dash of three characters wide is too much.
	if s.Fits(reviewOf("⸻", shapes["one word"])) {
		t.Error("the dialog claims to fit what it can't")
	}
}

func TestBrokenLinesKeepEveryLetter(t *testing.T) {
	measure := func(s string) int { return len(s) }
	const label = "a bbbbbbbbbbbbbbbbbbbbbbb cc ddddddddd e"
	for _, tight := range []bool{false, true} {
		lines := breakLines(measure, 10, label, tight)
		for _, line := range lines {
			if len(line) > 10 {
				t.Error("too wide", line)
			}
		}
		plain := func(s string) string { return strings.ReplaceAll(s, " ", "") }
		if plain(strings.Join(lines, "")) != plain(label) {
			t.Errorf("lost text in %q", lines)
		}
	}
}

func TestFramesNeedNoMemory(t *testing.T) {
	for name, view := range testFrames() {
		s, frame := testScreen(t)
		s.Draw(frame, view)
		// Past the last early stage no new label is due.
		view.Now = view.Now.Add(2 * time.Second)
		s.Advance(frame, view)
		if allocs := testing.AllocsPerRun(50, func() {
			view.Now = view.Now.Add(40 * time.Millisecond)
			s.Advance(frame, view)
		}); allocs != 0 {
			t.Errorf("%s: %v allocations per frame", name, allocs)
		}
	}
}

func benchmarkFrames(b *testing.B, step Step) {
	s, frame := testScreen(b)
	view := testView(step)
	s.Draw(frame, view)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		// The apply passes through every stage of its two seconds.
		view.Now = began.Add(time.Duration(i%50) * theme.EventApplyFrame)
		s.Advance(frame, view)
	}
}

func BenchmarkSceneFrame(b *testing.B) { benchmarkFrames(b, Browse) }
func BenchmarkApplyFrame(b *testing.B) { benchmarkFrames(b, Applying) }

func BenchmarkFullPage(b *testing.B) {
	s, frame := testScreen(b)
	for b.Loop() {
		s.Draw(frame, testView(Browse))
	}
}

func BenchmarkDialog(b *testing.B) {
	s, frame := testScreen(b)
	for b.Loop() {
		s.Draw(frame, testView(Review))
	}
}

func BenchmarkStillLayer(b *testing.B) {
	for b.Loop() {
		paintStill(aurora)
	}
}
