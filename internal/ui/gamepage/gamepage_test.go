package gamepage

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

var (
	tv      = image.Rect(0, 0, theme.Width, theme.Height)
	evening = time.Date(2026, 12, 31, 20, 15, 0, 0, time.UTC)
	allSix  = []Item{{gamescene.StartIcon, "Start", "From your in-game save", "Start", ""}, {gamescene.CheckpointsIcon, "Checkpoints", "Latest today 19:42", "Open", ""},
		{gamescene.EventSaveIcon, "Event save", "The copy that gets the gifts", "Open", ""}, {gamescene.EventsIcon, "Events", "3 to choose from", "Open", ""},
		{gamescene.BackupsIcon, "Save backups", "3 copies of your event save", "Open", ""}, {gamescene.RemoveIcon, "Remove", "From Recently played", "Open", ""}}
)

func art(t testing.TB, system string, ink color.Color, size image.Point) *gamehome.Tile {
	t.Helper()
	box := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(box, box.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, box); err != nil {
		t.Fatal(err)
	}
	tile, err := gamehome.NewTile(system, &data)
	if err != nil {
		t.Fatal(err)
	}
	return tile
}

func cards(t testing.TB) View {
	tile := art(t, "gba", color.RGBA{R: 210, G: 40, B: 30, A: 255}, image.Pt(300, 200))
	subject := &Subject{Title: "Harbor Trail: Letters from the Lighthouse Keeper", Console: "Game Boy Advance",
		Look: tile.Tint(gamescene.LookOf(gamescene.Waterfall, gamescene.Page)), Art: tile.Front()}
	return View{State: &State{Subject: subject, Detail: "Choose where to start", Items: allSix}, Section: "Games", Settings: true, Now: evening, Animated: true}
}

func points(t testing.TB, count int) View {
	view := cards(t)
	view.State = &State{Subject: view.Subject, List: "Checkpoints", Detail: "Choose where to continue"}
	for i := range count {
		view.Items = append(view.Items, Item{gamescene.CheckpointsIcon, fmt.Sprint("Lighthouse ", i), "Today 18:05", "Continue", ""})
	}
	return view
}

func failed(t testing.TB) View {
	view := cards(t)
	view.State = &State{Subject: view.Subject, Problem: &Problem{Headline: "The games service does not answer", Text: "Check that gaming is on in Iglo-OS. Then try again.", Back: "To the game"},
		Items: []Item{{gamescene.RefreshIcon, "Try again", "Start it once more", "Try again", ""}, {gamescene.StartIcon, "Back to the game", "Choose another start", "Back to the game", ""}}}
	return view
}

func wolfApps(count int) View {
	frame := gamescene.Page
	if count > theme.GameTilesShown {
		frame = gamescene.Grid
	}
	view := View{State: &State{Subject: &Subject{Title: "Wolf apps", Console: "Wolf apps", Look: gamescene.LookOf(gamescene.Ridge, frame)}, Apps: true}, Section: "Games", Settings: true, Now: evening, Animated: true}
	for i := range count {
		view.Items = append(view.Items, Item{Name: fmt.Sprint([]string{"Steam ", "Living room computer with a keyboard ", "EmulationStation", "Kodi"}[i%4], i), Action: "Start"})
	}
	return view
}

func words(steps ...string) View {
	view := wolfApps(1)
	view.State = &State{Subject: view.Subject, Words: &Words{Meta: "Wolf apps", Heading: "Pair this TV with Wolf", Text: "You do this once.", Steps: steps},
		Items: []Item{{gamescene.ArrowIcon, "Show the PIN", "", "Show the PIN", ""}}}
	return view
}

func question(t testing.TB) View {
	view := points(t, 8)
	view.At, view.Notice = 6, ""
	view.Dialog = &Dialog{Meta: "Today 19:50", Heading: "Restore the event save?", Text: "Before an event. The present event save is backed up first.",
		Fact: "Your main save", Value: "Stays as it is", Buttons: []string{"Cancel", "Restore"}}
	return view
}

func (v View) on(focus int) View {
	v.Focus = focus
	v.Reveal()
	return v
}

func newScreen(t testing.TB) (*Screen, *gamescene.Stage, *image.RGBA) {
	t.Helper()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return s, gamescene.NewStage(&gamescene.Stills{}), image.NewRGBA(tv)
}

func clone(frame *image.RGBA) *image.RGBA {
	again := image.NewRGBA(frame.Rect)
	copy(again.Pix, frame.Pix)
	return again
}

// strays counts the pixels that differ outside the regions.
func strays(a, b *image.RGBA, regions []image.Rectangle) (count int) {
	for y := range theme.Height {
		if bytes.Equal(a.Pix[y*a.Stride:][:a.Stride], b.Pix[y*b.Stride:][:b.Stride]) {
			continue
		}
		for x := range theme.Width {
			inside := a.RGBAAt(x, y) == b.RGBAAt(x, y)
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

// leaving is a start in all its steps and words.
func leaving(view View, steps int) (all []View) {
	still := view
	still.Starting = NotStarting
	all = append(all, still, view)
	for view.Step = range steps + 1 {
		all = append(all, view)
	}
	for _, view.Starting = range []Start{Preparing, Closing, Slow} {
		all = append(all, view)
	}
	return all
}

// A move must end up the same as a full page and report all that it touched.
func TestChangesMatchAFullPage(t *testing.T) {
	header := func(v View, h Header) View { v.Header = h; return v }
	page, list, problem := cards(t), points(t, 9), failed(t)
	failed := list
	failed.Notice = strings.Repeat("The save could not be used. ", 4)
	event := page
	state := *page.State
	state.EventSave, state.Items = true, allSix[:2]
	event.State = &state
	none := points(t, 0)
	starts, resumes := page, list
	starts.Starting, resumes.Starting = Pressed, Pressed
	last, atOnce, versions := resumes.on(8), starts, starts
	atOnce.Step = theme.GameStartSteps
	two := *page.State
	two.Version, two.Versions = "Europe", "3 versions"
	versions.State = &two
	flows := map[string][]View{
		"empty":    {none, header(none, AtHome), none},
		"starts":   leaving(starts, theme.GameStartSteps),
		"at once":  {page, atOnce},
		"versions": leaving(versions, theme.GameStartSteps),
		"resumes":  leaving(resumes, theme.GameStartSteps),
		"last":     leaving(last, theme.GameStartSteps),
		"cards":    {page, page.on(1), page.on(2), page.on(5), page.on(4), page.on(3), page.on(0), header(page, AtSettings), header(page, AtHome), page},
		"event":    {event, event.on(1), event.on(0)},
		"words":    {words("One", "Two"), header(words("One", "Two"), AtHome), words("One", "Two")},
		"problem":  {problem, problem.on(1), header(problem, AtHome), problem},
		"dialog":   {question(t).on(0), question(t).on(1), question(t).on(0)},
	}
	stopped := wolfApps(20)
	stopped.Problem = &Problem{Headline: "The app stopped by itself", Text: "Moonlight ended with an error."}
	for name, from := range map[string]View{"list": list, "failed list": failed, "apps": wolfApps(5), "one app": wolfApps(1), "grid of apps": wolfApps(23), "apps, stopped": stopped} {
		for i := range from.Items {
			from = from.on(i)
			flows[name] = append(flows[name], from)
		}
		for i := range from.Items {
			from = from.on(len(from.Items) - 1 - i)
			flows[name] = append(flows[name], from)
		}
		flows[name] = append(flows[name], header(from, AtHome))
	}
	for name, steps := range flows {
		t.Run(name, func(t *testing.T) {
			s, stage, dst := newScreen(t)
			s.Draw(dst, stage, steps[0])
			for i, after := range steps[1:] {
				old := clone(dst)
				regions := s.DrawChange(dst, steps[i], after)
				if n := strays(old, dst, regions); n > 0 {
					t.Errorf("step %d changes %d pixels outside its regions", i, n)
				}
				if len(regions) > theme.GameRegions-2 { // the header buttons come with them
					t.Errorf("step %d has %d regions", i, len(regions))
				}
				full := image.NewRGBA(tv)
				s.Draw(full, stage, after)
				if n := strays(full, dst, nil); n > 0 {
					t.Errorf("step %d differs from a full page in %d pixels", i, n)
				}
			}
		})
	}
}

func TestClockMatchesAFullPage(t *testing.T) {
	s, stage, dst := newScreen(t)
	view := cards(t)
	view.Now = time.Date(2026, 9, 30, 23, 59, 0, 0, time.UTC)
	s.Draw(dst, stage, view)
	view.Now = view.Now.Add(time.Minute)
	s.DrawTime(dst, view.Now)
	full := image.NewRGBA(tv)
	s.Draw(full, stage, view)
	if n := strays(full, dst, nil); n > 0 {
		t.Errorf("%d pixels differ", n)
	}
}

// Nothing moves behind text, cards, rows or the box art, in any scene.
func TestSceneStaysClearOfThePage(t *testing.T) {
	for place := range gamescene.Places {
		long := cards(t)
		long.State = &State{Subject: &Subject{Title: "Harbor", Console: strings.Repeat("Long Console ", 9), Art: long.Art}, Items: allSix}
		for name, view := range map[string]View{"cards": cards(t), "list": points(t, 7), "long name": long} {
			view.Look = gamescene.LookOf(place, gamescene.Page)
			s, stage, dst := newScreen(t)
			s.Draw(dst, stage, view)
			still := clone(dst)
			header := topbar.SectionTimeBounds()
			header.Min.X = 0
			keep := []image.Rectangle{header, image.Rect(0, 0, theme.GameTextEnd*theme.EventScale, theme.Height)}
			if view.List == "" {
				keep = append(keep, view.artArea(), image.Rect(0, theme.GamePageCards, theme.Width, theme.Height))
			}
			moved := false
			for range 80 {
				view.Now = view.Now.Add(theme.EventFrame)
				old := clone(dst)
				regions, page := s.Advance(dst, view.Now)
				if page || len(regions) > theme.GameRegions || strays(old, dst, regions) > 0 {
					t.Fatalf("%s at %d: page %v, %d regions, %d pixels outside them", name, place, page, len(regions), strays(old, dst, regions))
				}
				moved = moved || len(regions) > 0
			}
			for _, area := range keep {
				for y := area.Min.Y; y < area.Max.Y; y++ {
					from, to := dst.PixOffset(area.Min.X, y), dst.PixOffset(area.Min.X, y)+4*area.Dx()
					if !bytes.Equal(still.Pix[from:to], dst.Pix[from:to]) {
						t.Fatalf("%s at %d: something moved in %v", name, place, area)
					}
				}
			}
			if !moved {
				t.Errorf("%s at %d stands still", name, place)
			}
		}
	}
}

// The page before may still be on its way to this scene.
func TestOpensInItsOwnColours(t *testing.T) {
	other := gamescene.LookOf(gamescene.Harbour, gamescene.Page)
	for _, animated := range []bool{true, false} {
		for _, wait := range []time.Duration{0, theme.GameRest, theme.GameRest + theme.GameChange/2} {
			s, stage, dst := newScreen(t)
			view := cards(t)
			view.Animated = animated
			stage.Select(other, view.Now, animated)
			stage.Paint(dst, tv)
			stage.Stills.Get(view.Look)
			stage.Select(view.Look, view.Now, animated)
			for passed := time.Duration(0); passed < wait; passed += 20 * time.Millisecond {
				view.Now = view.Now.Add(20 * time.Millisecond)
				stage.Tick(dst, view.Now)
			}
			s.Draw(dst, stage, view)
			want := image.NewRGBA(tv)
			fresh, own, _ := newScreen(t)
			fresh.Draw(want, own, view)
			// The moving parts can be further here than on a new stage.
			if stage.Look() != view.Look || stage.Changing() || strays(want, dst, nil) > theme.Width*theme.Height/20 {
				t.Errorf("animated %v after %v: another scene shows", animated, wait)
			}
		}
	}
}

// The movement goes on where the page before had it.
func TestTakesOverTheRunningScene(t *testing.T) {
	s, stage, dst := newScreen(t)
	view := cards(t)
	stage.Select(view.Look, view.Now, true)
	stage.Paint(dst, tv)
	for range 31 {
		view.Now = view.Now.Add(theme.EventFrame)
		stage.Tick(dst, view.Now)
	}
	before := clone(dst)
	s.Draw(dst, stage, view)
	free := image.Rect(theme.GameTextEnd*theme.EventScale, topbar.SectionTimeBounds().Max.Y+4, view.artArea().Min.X-4, theme.GamePageCards-4)
	outside := []image.Rectangle{image.Rect(0, 0, free.Min.X, theme.Height), image.Rect(0, 0, theme.Width, free.Min.Y),
		image.Rect(free.Max.X, 0, theme.Width, theme.Height), image.Rect(0, free.Max.Y, theme.Width, theme.Height)}
	if n := strays(before, dst, outside); n > 0 {
		t.Errorf("%d pixels of the scene jumped", n)
	}
}

func TestLateArt(t *testing.T) {
	for _, animated := range []bool{true, false} {
		s, stage, dst := newScreen(t)
		view := cards(t)
		view.Animated = animated
		tinted, front := view.Look, view.Art
		view.Look, view.Art = gamescene.LookOf(gamescene.Waterfall, gamescene.Page), nil
		s.Draw(dst, stage, view)
		view.Look, view.Art = tinted, front
		s.Draw(dst, stage, view)
		spot := view.artArea().Inset(theme.GamePageArtRing)
		if got := dst.RGBAAt(spot.Min.X+40, spot.Min.Y+40); got.R < 200 || spot.Size() != front.Size() {
			t.Errorf("no box art at %v, %v", spot, got)
		}
		pages := 0
		for range 200 {
			if !s.Waiting() {
				break
			}
			view.Now = view.Now.Add(theme.GameChangeFrame)
			if _, page := s.Advance(dst, view.Now); page {
				pages++
				s.Draw(dst, stage, view)
			}
			time.Sleep(time.Millisecond) // for the painter beside the page
		}
		if s.Waiting() || stage.Look() != tinted || animated != (pages == 1) {
			t.Errorf("animated %v: waiting %v after %d pages", animated, s.Waiting(), pages)
		}
	}
}

func TestLongTextsStayInTheirArea(t *testing.T) {
	for _, letter := range []string{"W", "漢", "j", "Ŵ"} {
		long := strings.Repeat(letter, 30) + " " + strings.Repeat(strings.Repeat(letter, 5)+" ", 20)
		plain, wide := cards(t), cards(t)
		plain.Look = gamescene.LookOf(gamescene.Waterfall, gamescene.Page)
		subject := *plain.Subject
		subject.Title, subject.Console = long, long
		wide.State = &State{Subject: &subject, EventSave: true, Detail: long, Items: []Item{{gamescene.StartIcon, long, long, "Start", ""}, allSix[1], {gamescene.RemoveIcon, "Remove", long, "Open", ""}}}
		state := *wide.State
		state.Subject = plain.Subject
		plain.State, plain.Notice, wide.Notice = &state, "", long
		text := func(v View) []image.Rectangle {
			areas := []image.Rectangle{image.Rect(theme.Left-theme.GameTilePad, 0, theme.Left+theme.EventTextWidth, theme.EventCardTop), image.Rect(theme.Left, 0, topbar.SectionTimeBounds().Min.X, theme.EventMetaY)}
			for i := range v.Items {
				inner := v.place(i)
				inner.Max.X -= theme.EventCardPad
				areas = append(areas, inner)
			}
			return areas
		}
		s, stage, dst := newScreen(t)
		s.Draw(dst, stage, plain)
		other := image.NewRGBA(tv)
		s.Draw(other, stage, wide)
		if n := strays(dst, other, text(wide)); n > 0 {
			t.Errorf("%s: a card or the title paints %d pixels outside", letter, n)
		}
		short := points(t, 7)
		full := short
		names := State{Subject: &subject, List: "Checkpoints", Detail: long}
		for range 7 {
			names.Items = append(names.Items, Item{gamescene.CheckpointsIcon, long, long, "Continue", ""})
		}
		full.State = &names
		subject.Look = short.Look
		s.Draw(dst, stage, short)
		s.Draw(other, stage, full)
		inside := []image.Rectangle{image.Rect(theme.Left-theme.GameTilePad, 0, theme.Left+theme.EventTextWidth-theme.EventCardBorder, theme.GameListTop)}
		for i := range theme.GameListRows {
			row := short.place(i)
			row.Max.X -= theme.GameListTextRight
			inside = append(inside, row)
		}
		if n := strays(dst, other, inside); n > 0 {
			t.Errorf("%s: a row paints %d pixels outside", letter, n)
		}
	}
}

// A long title leaves room for the longest problem above its cards.
func TestProblemFitsAboveTheCards(t *testing.T) {
	view := failed(t)
	subject, state := *view.Subject, *view.State
	subject.Title = strings.Repeat("Lighthouse keepers ", 9)
	state.Subject = &subject
	state.Problem = &Problem{}
	view.State = &state
	s, stage, dst := newScreen(t)
	s.Draw(dst, stage, view)
	state.Problem = &Problem{Headline: strings.Repeat("Jungle problem ", 9), Text: strings.Repeat("quite long advice ", 20)}
	full := image.NewRGBA(tv)
	s.Draw(full, stage, view)
	area := image.Rect(theme.Left-theme.GameTilePad, theme.EventMetaY, theme.Left+theme.EventTextWidth, view.place(0).Min.Y)
	if n := strays(dst, full, []image.Rectangle{area}); n > 0 {
		t.Errorf("%d pixels outside", n)
	}
}

// Every answer of the service has to be readable in full.
func TestLongErrorsFitTheDialog(t *testing.T) {
	s, _, _ := newScreen(t)
	view := question(t)
	view.Dialog.Meta, view.Dialog.Error = strings.Repeat("Wide Title ", 18), strings.Repeat("The save could not be used. ", 8)
	view.Dialog.Heading = "Remove from Recently played?"
	if plan := s.plan(&view); !plan.Fits || !plan.Box.In(image.Rect(theme.Left, theme.SafeY, theme.Right, theme.Bottom)) {
		t.Errorf("fits %v in %v", plan.Fits, plan.Box)
	}
}

func TestMove(t *testing.T) {
	page, five, list, ask := cards(t).State, *cards(t).State, points(t, 3).State, question(t).State
	five.Items = allSix[:5]
	for _, test := range []struct {
		name  string
		state *State
		at    int
		key   input.Kind
		want  int
		stays bool
	}{
		{"right", page, 0, input.Right, 1, true},
		{"right at the end of a row", page, 2, input.Right, 2, true},
		{"left at the start of a row", page, 3, input.Left, 3, true},
		{"down", page, 1, input.Down, 4, true},
		{"down to the last card", &five, 2, input.Down, 4, true},
		{"right without a card", &five, 4, input.Right, 4, true},
		{"down in the last row", &five, 3, input.Down, 3, true},
		{"up", page, 5, input.Up, 2, true},
		{"up to the header", page, 1, input.Up, 1, false},
		{"list down", list, 0, input.Down, 1, true},
		{"list end", list, 2, input.Down, 2, true},
		{"list up", list, 1, input.Up, 0, true},
		{"list to the header", list, 0, input.Up, 0, false},
		{"list sideways", list, 1, input.Right, 1, true},
		{"dialog right", ask, 0, input.Right, 1, true},
		{"dialog end", ask, 1, input.Right, 1, true},
		{"dialog left", ask, 1, input.Left, 0, true},
		{"dialog up", ask, 0, input.Up, 0, true},
		{"nothing down", points(t, 0).State, 0, input.Down, 0, true},
		{"nothing up", points(t, 0).State, 0, input.Up, 0, false},
	} {
		if at, stays := test.state.Move(test.at, test.key); at != test.want || stays != test.stays {
			t.Errorf("%s: %d, %v", test.name, at, stays)
		}
	}
}

func TestHints(t *testing.T) {
	page, list := cards(t), points(t, 2)
	opening := page
	opening.Opening = true
	settings, home := page, list
	settings.Header, home.Header = AtSettings, AtHome
	starting := page
	starting.Starting = Pressed
	one, onlyOne := points(t, 1), failed(t)
	alone := *onlyOne.State
	alone.Items = alone.Items[1:]
	onlyOne.State = &alone
	game, app := page, wolfApps(5)
	game.Starting, app.Starting = Handover, Handover
	for name, test := range map[string]struct {
		view View
		want string
	}{
		"game":     {game, "Back on the remote Stop the game, Hold Home On a controller"},
		"app":      {app, "Back on the remote Stop the app, Hold Home On a controller"},
		"start":    {page, "Arrows Move, OK Start, Back Return"},
		"card":     {page.on(3), "Arrows Move, OK Open, Back Return"},
		"opening":  {opening, "Back Return"},
		"starting": {starting, "Back Cancel"},
		"apps":     {wolfApps(5), "Left and Right Browse, OK Start, Back Return"},
		"grid":     {wolfApps(8), "Arrows Browse, OK Start, Back Return"},
		"words":    {words(), "OK Show the PIN, Back Return"},
		"problem":  {failed(t), "Left and Right Move, OK Try again, Back To the game"},
		"way out":  {onlyOne, "OK Back to the game, Back Return"},
		"list":     {list, "Up and Down Move, OK Continue, Back Return"},
		"one row":  {one, "OK Continue, Back Return"},
		"none":     {points(t, 0), "Back Return"},
		"settings": {settings, "OK Settings, Right Home, Down Choices, Back Return"},
		"home":     {home, "OK Home, Left Settings, Down Checkpoints, Back Return"},
	} {
		var all []string
		for _, hint := range keys(&test.view) {
			all = append(all, hint.Key+" "+hint.Action)
		}
		if got := strings.Join(all, ", "); got != test.want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// Start stays where it is when the answer of the service adds cards.
func TestStartNeverJumps(t *testing.T) {
	view := cards(t)
	place := view.place(0)
	for count := 1; count < len(allSix); count++ {
		state := *view.State
		state.Items = allSix[:count]
		if less := (View{State: &state}); less.place(0) != place {
			t.Errorf("with %d cards Start stands at %v", count, less.place(0))
		}
	}
}

func TestIdleFramesNeedNoMemory(t *testing.T) {
	for name, view := range map[string]View{"cards": cards(t), "list": points(t, 8), "apps": wolfApps(5), "grid": wolfApps(20), "words": words("One")} {
		s, stage, dst := newScreen(t)
		s.Draw(dst, stage, view)
		if n := testing.AllocsPerRun(60, func() {
			view.Now = view.Now.Add(theme.EventFrame)
			s.Advance(dst, view.Now)
		}); n > 0 {
			t.Errorf("%s: %v allocations per frame", name, n)
		}
	}
}

func TestListScrolls(t *testing.T) {
	view := points(t, 8)
	var firsts []int
	for _, at := range []int{0, 4, 5, 7, 4, 3, 2, 0} {
		view = view.on(at)
		firsts = append(firsts, view.First)
	}
	if want := []int{0, 0, 1, 3, 3, 3, 2, 0}; !slices.Equal(firsts, want) {
		t.Errorf("first rows %v, want %v", firsts, want)
	}
	view.Notice = "An error"
	if view = view.on(4); view.First != 1 || view.place(4).Max.Y > theme.GameListBelow {
		t.Errorf("under an error the list starts at %d", view.First)
	}
}

func benchmark(b *testing.B, from, to View) {
	s, stage, dst := newScreen(b)
	s.Draw(dst, stage, from)
	b.ReportAllocs()
	for b.Loop() {
		s.DrawChange(dst, from, to)
		from, to = to, from
	}
}

func BenchmarkCard(b *testing.B)   { benchmark(b, cards(b), cards(b).on(1)) }
func BenchmarkRow(b *testing.B)    { benchmark(b, points(b, 8), points(b, 8).on(1)) }
func BenchmarkScroll(b *testing.B) { benchmark(b, points(b, 8).on(4), points(b, 8).on(5)) }

func BenchmarkFullPage(b *testing.B) {
	for name, view := range map[string]View{"cards": cards(b), "list": points(b, 8), "dialog": question(b)} {
		b.Run(name, func(b *testing.B) {
			s, stage, dst := newScreen(b)
			for b.Loop() {
				s.Draw(dst, stage, view)
			}
		})
	}
}

// The first page of a game from a list, whose scene was never painted.
func BenchmarkOpenNewScene(b *testing.B) {
	view := cards(b)
	for b.Loop() {
		b.StopTimer()
		s, stage, dst := newScreen(b)
		b.StartTimer()
		s.Draw(dst, stage, view)
	}
}

func BenchmarkFrame(b *testing.B) {
	s, stage, dst := newScreen(b)
	view := cards(b)
	s.Draw(dst, stage, view)
	b.ReportAllocs()
	for b.Loop() {
		view.Now = view.Now.Add(theme.EventFrame)
		s.Advance(dst, view.Now)
	}
}
