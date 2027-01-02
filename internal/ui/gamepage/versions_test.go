package gamepage

import (
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

func versioned(t testing.TB, items int) View {
	view := cards(t)
	view.State = &State{Subject: view.Subject, Detail: "Choose where to start", Items: allSix[:items], Version: "USA and Europe, revision 2", Versions: "13 versions",
		Note: "Your save is in another version: Europe"}
	return view
}

func TestVersionButtonMoves(t *testing.T) {
	for _, test := range []struct {
		items, at int
		key       input.Kind
		to        int
		stays     bool
	}{
		{5, 0, input.Up, 5, true}, {5, 2, input.Up, 5, true}, {5, 4, input.Up, 1, true},
		{5, 5, input.Up, 5, false}, {5, 5, input.Down, 0, true}, {5, 5, input.Left, 5, true}, {5, 5, input.Right, 5, true},
		{1, 1, input.Down, 0, true}, {1, 0, input.Up, 1, true},
	} {
		if to, stays := versioned(t, test.items).Move(test.at, test.key); to != test.to || stays != test.stays {
			t.Errorf("%+v: %d %v", test, to, stays)
		}
	}
	if at, stays := cards(t).Move(0, input.Up); at != 0 || stays {
		t.Error("one version has no button", at, stays)
	}
}

func TestVersionButtonMatchesAFullPage(t *testing.T) {
	view := versioned(t, 5)
	list := points(t, 9)
	for i := range list.Items {
		list.Items[i].Name = strings.Repeat("USA and Europe, revision 2 ", 1+i%3)
	}
	list.Items[0].Mark = "Chosen"
	atHome := view.on(5)
	atHome.Header = AtHome
	for name, steps := range map[string][]View{
		"button": {view, view.on(5), atHome, view.on(5), view.on(0), view.on(4)},
		"list":   {list, list.on(1), list.on(0), list.on(8), list.on(0)},
	} {
		s, stage, dst := newScreen(t)
		before := steps[0]
		s.Draw(dst, stage, before)
		for i, after := range steps[1:] {
			old := clone(dst)
			regions := s.DrawChange(dst, before, after)
			if n := strays(old, dst, regions); n > 0 {
				t.Errorf("%s step %d changes %d pixels outside its regions", name, i, n)
			}
			full := clone(dst)
			s.Draw(full, stage, after)
			if n := strays(full, dst, nil); n > 0 {
				t.Errorf("%s step %d differs from a full page in %d pixels", name, i, n)
			}
			before = after
		}
	}
}

// The button and the note stay above the cards and clear of the box art.
func TestLongVersionNames(t *testing.T) {
	s, _, _ := newScreen(t)
	for _, title := range []string{"Sky", longTitle, strings.Repeat("The Long Way Home ", 12)} {
		view := versioned(t, 6)
		subject := *view.Subject
		subject.Title = title
		view.Subject, view.Version = &subject, strings.Repeat("Not for sale, ", 12)
		area := s.versionArea(&view)
		note := s.versionAt(&view).Y - theme.GameVersionButton + theme.GameVersionNote + theme.GamePageNoticeLine
		if area.Max.X > theme.Left+theme.EventTextWidth || note >= view.place(0).Min.Y {
			t.Errorf("%q: button %v, note until %d", title, area, note)
		}
	}
}

const longTitle = "Harbor Trail: Letters from the Lighthouse Keeper and the Fox"
