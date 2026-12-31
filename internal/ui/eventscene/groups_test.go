package eventscene

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// The catalog of 2026-12-30 has 57 events for Emerald: 4 tickets, 49 Pokémon
// and 4 eggs. These are the ids without their titles.
const pokemonIDs = `10aniv-absol 10aniv-alakazam 10aniv-articuno 10aniv-blastoise 10aniv-blaziken 10aniv-bulbasaur 10aniv-celebi 10aniv-charizard 10aniv-dragonite 10aniv-entei 10aniv-espeon 10aniv-fly-pikachu
10aniv-latias 10aniv-latios 10aniv-moltres 10aniv-pikachu 10aniv-raikou 10aniv-suicune 10aniv-typhlosion 10aniv-tyranitar 10aniv-umbreon 10aniv-zapdos
10anniv-articuno 10anniv-charizard 10anniv-entei 10anniv-hooh 10anniv-latias 10anniv-latios 10anniv-lugia 10anniv-pikachu 10anniv-raikou 10anniv-suicune
aura-mew doel-deoxys jeremy-ekans jeremy-gengar jeremy-golduck jeremy-growlithe jeremy-machamp jeremy-staryu
jeremy-tauros jeremy-vileplume jeremy-vulpix mattle-hooh mystry-mew rocks-metang space-deoxys wishmkr-jirachi shiny-wishmkr-jirachi`

func emerald() (events []Event) {
	for _, title := range []string{"Aurora Ticket", "Mystic Ticket", "Old Sea Map", "Eon Ticket"} {
		events = append(events, Event{ID: strings.ReplaceAll(strings.ToLower(title), " ", "-"), Title: title, Detail: "Queue it in English Pokémon Emerald.", Group: Tickets})
	}
	for _, id := range strings.Fields(pokemonIDs) {
		events = append(events, Event{ID: id, Title: strings.ToUpper(id), Detail: "Level 70. Knows Light Screen. Holds Light Ball.", Group: Pokemon})
	}
	for _, name := range []string{"Pichu", "Skitty", "Swablu", "Zigzagoon"} {
		events = append(events, Event{ID: "box-" + strings.ToLower(name), Title: "Pokémon Box " + name + " Egg", Detail: "Level 5. Knows Extreme Speed.", Group: Eggs})
	}
	return events
}

func emeraldView(step Step, selected int) View {
	view := testView(step)
	view.Events, view.Selected = emerald(), selected
	return view
}

func TestGroupsOfEmerald(t *testing.T) {
	st := State{Events: emerald()}
	if len(st.Events) != 57 || !st.Tabs() || !slices.Equal(st.tabs(), []int{0, 1, 2}) || len(st.members(1)) != 49 {
		t.Fatal(len(st.Events), st.tabs(), len(st.members(1)))
	}
	for name, tc := range map[string]struct {
		groups []string
		tabs   []int
	}{
		"none": {[]string{"", ""}, []int{3}}, "one": {[]string{Eggs, Eggs}, []int{2}},
		"without eggs": {[]string{Pokemon, Tickets}, []int{0, 1}}, "unknown": {[]string{"berries", ""}, []int{3}},
		"mixed": {[]string{"", Pokemon}, []int{1, 3}},
	} {
		st := State{}
		for _, group := range tc.groups {
			st.Events = append(st.Events, Event{Group: group})
		}
		if !slices.Equal(st.tabs(), tc.tabs) || st.Tabs() != (len(tc.tabs) > 1) {
			t.Errorf("%s: tabs %v", name, st.tabs())
		}
	}
}

func TestMovesStayInTheGroup(t *testing.T) {
	// A catalog can list its groups in any order.
	st := State{Events: []Event{{ID: "a", Group: Pokemon}, {ID: "b", Group: Tickets}, {ID: "c", Group: Pokemon}, {ID: "d", Group: Eggs}}}
	for _, tc := range [][3]int{{0, 1, 2}, {2, 1, 2}, {2, -1, 0}, {0, -1, 0}, {1, 1, 1}, {1, -1, 1}} {
		if got := st.Beside(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%d by %d gives %d", tc[0], tc[1], got)
		}
	}
	places := map[string]string{st.TabOf(0): "c", st.TabOf(3): "gone"}
	for _, tc := range [][3]int{{1, 1, 2}, {1, -1, 1}, {2, 1, 3}, {3, 1, 3}, {3, -1, 2}, {2, -1, 1}} {
		if got := st.Switch(tc[0], tc[1], places); got != tc[2] {
			t.Errorf("switch from %d by %d gives %d", tc[0], tc[1], got)
		}
	}
}

func TestPokemonScenes(t *testing.T) {
	seen := map[look]bool{}
	for _, event := range emerald() {
		l := lookOf(event)
		seen[l] = true
		if want := map[string]icon{Pokemon: ball, Eggs: egg}[event.Group]; event.Group != Tickets && iconOf(event) != want {
			t.Error(event.ID, "has icon", iconOf(event))
		}
		if land := l > azure; land != (event.Group != Tickets) || (l == cottage) != (event.Group == Eggs) {
			t.Error(event.ID, "has look", l)
		}
	}
	for l := dusk; l < looks; l++ {
		if !seen[l] {
			t.Error("no event uses look", l)
		}
	}
	for id, want := range map[string]look{"10aniv-celebi": forest, "shiny-wishmkr-jirachi": starry, "space-deoxys": ribbons,
		"10anniv-lugia": lake, "10aniv-suicune": lake, "mattle-hooh": sunset, "10aniv-entei": sunset, "10aniv-moltres": sunset,
		"10aniv-charizard": sunset, "10aniv-blaziken": sunset, "aura-mew": pink, "mystry-mew": pink} {
		if got := meadowOf(id); got != want {
			t.Error(id, "has look", got)
		}
	}
	for _, name := range []string{"latias", "raikou", "pikachu"} {
		if meadowOf("10aniv-"+name) != meadowOf("10anniv-"+name) {
			t.Error(name, "looks different in another event")
		}
	}
	for _, id := range []string{"", "-", "mewtwo", "é"} {
		if l := meadowOf(id); l < dusk || l >= cottage {
			t.Errorf("%q has look %d", id, l)
		}
	}
}

func luminance(c color.RGBA) float64 {
	part := func(v uint8) float64 {
		if f := float64(v) / 255; f > .04045 {
			return math.Pow((f+.055)/1.055, 2.4)
		} else {
			return f / 12.92
		}
	}
	return .2126*part(c.R) + .7152*part(c.G) + .0722*part(c.B)
}

func contrast(a, b float64) float64 { return (max(a, b) + .05) / (min(a, b) + .05) }

// No palette of the land may read worse than the worst one of the sea.
func TestTextReadsAsWellAsOnTheSea(t *testing.T) {
	areas := map[string]image.Rectangle{
		"header": image.Rect(theme.Left, 0, theme.Right, theme.HeaderBaseline+theme.HeaderSpacing),
		"text":   image.Rect(theme.Left, theme.EventMetaY-theme.MinText, theme.Left+theme.EventTextWidth, theme.EventShelfY),
		"title":  image.Rect(theme.Left, theme.EventShelfY-theme.BrowserLabelSize, theme.Left+theme.EventTextWidth, theme.EventCardTop),
	}
	measure := func(l look) map[string]float64 {
		still, accent := paintStill(l), luminance(palettes[l].Accent)
		found := map[string]float64{
			"accent on dialog": contrast(accent, luminance(theme.EventDialog)), "ink on accent": contrast(accent, luminance(theme.EventInk)),
			"accent on card": contrast(accent, luminance(theme.EventCardChosen)), "mark on icon": contrast(accent, luminance(palettes[l].Mark)),
		}
		for name, area := range areas {
			brightest := 0.0
			for y := area.Min.Y / scale; y < area.Max.Y/scale; y++ {
				for x := area.Min.X / scale; x < area.Max.X/scale; x++ {
					brightest = max(brightest, luminance(still.RGBAAt(x, y)))
				}
			}
			found["white on "+name] = contrast(luminance(theme.Text), brightest)
			found["muted on "+name] = contrast(luminance(theme.EventMuted), brightest)
			if name == "text" {
				found["accent on text"] = contrast(accent, brightest)
			}
		}
		return found
	}
	worst := measure(mystic)
	for l := aurora; l <= azure; l++ {
		for name, ratio := range measure(l) {
			worst[name] = min(worst[name], ratio)
		}
	}
	for l := dusk; l < looks; l++ {
		for name, ratio := range measure(l) {
			if ratio < worst[name] {
				t.Errorf("look %d: %s has %.2f, the sea has %.2f", l, name, ratio, worst[name])
			}
		}
	}
}

func TestTabsLeaveRoom(t *testing.T) {
	s, frame := testScreen(t)
	view := emeraldView(Browse, 4)
	view.Events = append(view.Events, Event{ID: "x", Title: "Other"})
	for _, name := range []string{"Pokémon Emerald", strings.Repeat("W", 60)} {
		view.Game = name
		covered := s.drawShelf(frame, view)
		heading, tabs, arrows := covered[0], covered[1], covered[2]
		if tabs.Overlaps(arrows) || tabs.Max.X > arrows.Min.X || tabs.Min.X < theme.Left+s.bold.Width(theme.BrowserLabelSize, s.bold.Fit(theme.BrowserLabelSize, heading.Dx(), name)) {
			t.Errorf("%s: tabs at %v, arrows at %v", name, tabs, arrows)
		}
		if tabs.Max.Y > theme.EventCardTop || tabs.Min.Y < theme.EventShelfY-theme.BrowserLabelSize {
			t.Error("tabs at", tabs)
		}
	}
}

func TestDialogWordsPerGroup(t *testing.T) {
	want := map[int][3]string{0: {"Where to collect", "Ready to claim", "Start the event save to collect it."},
		10: {"Where to find it", "Added to your box", "Start the event save to see it."},
		55: {"Where to find it", "Egg added to your box", "Start the event save. Take the egg along to hatch it."}}
	events := emerald()
	for i, words := range want {
		g := wordsOf(events[i])
		if got := [3]string{g.where, g.ready, g.start}; got != words {
			t.Error(i, got)
		}
	}
	if g := wordsOf(Event{ID: "eon-ticket", Group: Tickets}); g.ready != "Added to Key Items" {
		t.Error("the Eon Ticket says", g.ready)
	}
	if g := wordsOf(Event{ID: "azure-flute"}); g.ready != "Ready to claim" {
		t.Error("the flute says", g.ready)
	}
}

func TestHintsSayWhatTheKeysDo(t *testing.T) {
	s, frame := testScreen(t)
	grouped, plain := emeraldView(Browse, 4), testView(Browse)
	for name, tc := range map[string]struct {
		view     View
		remote   Focus
		header   Header
		settings bool
		want     string
	}{
		"row":              {grouped, OnRow, NoButton, true, "Left and Right Browse, Up Groups, OK Review, Back Return"},
		"tabs":             {grouped, OnTabs, NoButton, true, "Left and Right Change group, Down or OK Choose event, Up Header, Back Return"},
		"settings":         {grouped, OnHeader, AtSettings, true, "OK Settings, Right Home, Down or Back Groups"},
		"home":             {grouped, OnHeader, AtHome, true, "OK Home, Left Settings, Down or Back Groups"},
		"only home":        {grouped, OnHeader, AtHome, false, "OK Home, Down or Back Groups"},
		"row without tabs": {plain, OnRow, NoButton, true, "Left and Right Browse, OK Review, Back Return"},
		"settings, plain":  {plain, OnRow, AtSettings, true, "OK Settings, Right Home, Down or Back Events"},
		"home, plain":      {plain, OnRow, AtHome, true, "OK Home, Left Settings, Down or Back Events"},
	} {
		view := tc.view
		view.Remote, view.Header, view.Settings = tc.remote, tc.header, tc.settings
		var got []string
		for _, hint := range keys(view) {
			got = append(got, hint.Key+" "+hint.Action)
		}
		if strings.Join(got, ", ") != tc.want {
			t.Errorf("%s: %q", name, got)
		}
		// Moving to the header replaces the strip and nothing else.
		s.Draw(frame, view)
		full := bytes.Clone(frame.Pix)
		other := view
		other.Header = (view.Header + 1) % 3
		s.DrawHints(frame, other)
		if s.DrawHints(frame, view); !bytes.Equal(full, frame.Pix) {
			t.Error(name, "leaves old hints")
		}
	}
}

func TestFollowAnEvent(t *testing.T) {
	list := func(ids string) (st State) {
		for _, id := range strings.Fields(ids) {
			st.Events = append(st.Events, Event{ID: id, Group: map[byte]string{'t': Tickets, 'p': Pokemon, 'g': Eggs}[id[0]]})
		}
		return st
	}
	for _, tc := range []struct{ old, selected, now, want string }{
		{"t0 p0 p1 g0", "p1", "p1 g0 p0 t0", "p1"}, {"t0 p0 p1 g0", "p1", "t0 p0 g0", "p0"},
		{"t0 p0 p1 g0", "p0", "t0 p1 g0", "p1"}, {"p0 t0 p1 g0 p2", "p1", "p0 t0 g0 p2", "p2"},
		{"t0 p0 g0", "p0", "t0 p8 p9 g0", "p8"}, {"t0 p0 g0 g1", "p0", "t0 g0 g1", "g1"},
		{"t0 t1 p0 g0", "g0", "t0 t1 p0", "p0"}, {"t0 g0", "g0", "t0", "t0"},
	} {
		old, now := list(tc.old), list(tc.now)
		selected := slices.IndexFunc(old.Events, func(e Event) bool { return e.ID == tc.selected })
		if got := now.Events[now.Follow(old, selected, map[string]string{"Eggs": "g1"})].ID; got != tc.want {
			t.Errorf("%s from %q in %q gives %s", tc.selected, tc.old, tc.now, got)
		}
	}
}

// A held arrow draws a page for each step, so the scenes must all be there.
func TestScenesArePaintedOnce(t *testing.T) {
	s, frame := testScreen(t)
	view := emeraldView(Browse, 0)
	for view.Selected = range view.Events {
		s.Draw(frame, view)
	}
	before := s.stills
	for view.Selected = range view.Events {
		s.Draw(frame, view)
	}
	if s.stills != before || len(s.stills) != int(looks) {
		t.Fatal("a scene was painted again")
	}
}

func BenchmarkSelection(b *testing.B) {
	s, frame := testScreen(b)
	view := emeraldView(Browse, 4)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		view.Selected = 4 + i%49
		s.Draw(frame, view)
	}
}

func BenchmarkLandFrame(b *testing.B) {
	s, frame := testScreen(b)
	view := emeraldView(Browse, 10)
	s.Draw(frame, view)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		view.Now = began.Add(time.Duration(i) * theme.EventFrame)
		s.Advance(frame, view)
	}
}

func BenchmarkLandStillLayer(b *testing.B) {
	for l := dusk; l < looks; l++ {
		b.Run(fmt.Sprint(l), func(b *testing.B) {
			for b.Loop() {
				paintStill(l)
			}
		})
	}
}
