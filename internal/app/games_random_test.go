package app

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// lateFixture answers when the test lets it, also after a cancel. Each file has
// a title of its own, so a picture of the screen tells which one it was.
type lateFixture struct {
	groupFixture
	gate   *atomic.Pointer[chan struct{}]
	asking *atomic.Int32     // calls without an answer
	chosen map[string]string // by the ID of the group
}

func (f lateFixture) late() {
	f.asking.Add(1)
	defer f.asking.Add(-1)
	if gate := f.gate.Load(); gate != nil {
		<-*gate
	}
}

func (f lateFixture) files(group string) int {
	if oneFile(group) {
		return 1
	}
	return 3
}

func oneFile(id string) bool {
	last, _ := strconv.Atoi(id[len(id)-1:])
	return !strings.Contains(id, "_") && last%2 == 1
}

func (f lateFixture) Grouped(ctx context.Context, system, category, query, cursor string) (games.Page, error) {
	f.late()
	page, err := f.groupFixture.Grouped(ctx, system, category, query, cursor)
	for i := range page.Games {
		page.Games[i].Versions = f.files(page.Games[i].ID)
	}
	return page, err
}

func (f lateFixture) Versions(_ context.Context, id string) (games.Versions, error) {
	f.late()
	group, _, _ := strings.Cut(id, "_")
	list := games.Versions{Start: group, Known: true}
	for i := range f.files(group) {
		version := games.Version{Default: i == 0, Save: played, Game: games.Game{ID: group, SystemID: "gba", Version: "USA"}}
		if i > 0 {
			version.ID, version.Version = fmt.Sprint(group, "_", i), fmt.Sprint("Europe ", i)
			list.Start = version.ID // the last one has the newest save
			version.Save = played.Add(time.Duration(i) * time.Minute)
		}
		version.Title = "File " + version.ID
		list.List = append(list.List, version)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.chosen[group]; ok {
		list.Start = id
		for i := range list.List {
			list.List[i].Chosen = list.List[i].ID == id
		}
	}
	return list, nil
}

func (f lateFixture) Checkpoints(context.Context, string, games.Save) ([]games.Checkpoint, error) {
	f.late()
	return []games.Checkpoint{autoPoint(1), manualPoint(2)}, nil
}

func (f lateFixture) Random(ctx context.Context, system, category string) (games.Game, error) {
	f.late()
	game, err := f.groupFixture.Random(ctx, system, category)
	game.Versions = f.files("0" + game.ID)
	return game, err
}

func (f lateFixture) ChooseVersion(_ context.Context, id string) error {
	f.calls <- "choose " + id
	f.late()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil {
		return f.refuse
	}
	group, _, _ := strings.Cut(id, "_")
	f.chosen[group] = id
	return nil
}

// sawFile says that the player had the focus on what the call is about: Start on
// the page of that file, or its row among the versions.
func (p okPress) sawFile(fonts, bold *text.Fonts, call string) bool {
	words := strings.Fields(call)
	if len(words) > 3 { // from a checkpoint, and those are the same for each file
		return p.saw(fonts, strings.Replace(call, words[1], "g", 1), "")
	}
	called := "Called File " + words[1]
	if words[0] == "launch" {
		return (p.moved || focusedAt(p.screen, theme.GamePageCards, theme.EventCardHeight)) &&
			written(fonts, theme.MinText, p.screen, theme.GameGridTop-110, theme.GamePageCards-1, theme.Left+theme.EventNoteInset, theme.EventNote, called)
	}
	for row := range theme.GameListRows {
		top := theme.GameListTop + row*theme.GameListRow
		for _, detail := range []string{"Save from yesterday 10:00. " + called + ". D", "Save from yesterday 10:01. " + called, "Save from yesterday 10:02. " + called,
			called, called + ". D"} { // the last two while the saves are not known {
			if (p.moved || focusedAt(p.screen, top, theme.GameListRowHeight)) &&
				written(fonts, theme.MinText, p.screen, top+theme.GameListWhen, top+theme.GameListWhen+1, theme.Left+theme.GameListTextLeft, theme.EventMuted, detail) {
				return true
			}
		}
	}
	return false
}

// Categories, versions and random games answer in any order, or refuse. A game
// that starts and a version that is chosen are always what the player saw.
func TestAnyOrderOfCategoriesAndVersions(t *testing.T) {
	var launches, choices atomic.Int32
	t.Run("seeds", func(t *testing.T) {
		for seed := range uint64(6) {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				t.Parallel()
				started, chosen := anyCategory(t, seed, 90)
				launches.Add(int32(started))
				choices.Add(int32(chosen))
			})
		}
	})
	if launches.Load() < 12 || choices.Load() < 6 {
		t.Error("only", launches.Load(), "games started and", choices.Load(), "versions chosen")
	}
	t.Log(launches.Load(), "games started and", choices.Load(), "versions chosen")
}

func anyCategory(t *testing.T, seed uint64, steps int) (launches, choices int) {
	random := rand.New(rand.NewPCG(seed, 11))
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	bold, err := text.NewBold()
	if err != nil {
		t.Fatal(err)
	}
	f := lateFixture{testGroups(90, 40, 0, 9), new(atomic.Pointer[chan struct{}]), new(atomic.Int32), map[string]string{}}
	f.versions, f.random = map[string]games.Versions{}, []string{"all4", "all8", "platform2", "all6"}
	f.found = func(string) []games.Game {
		return []games.Game{groupGame("gba", f.categories[0], 2), groupGame("gba", f.categories[1], 5)}
	}
	g := testGames(t, f.extrasFixture)
	g.catalog, g.memory, g.limit = f, &gameMemory{}, 10*time.Second
	library := gameLibrary{gamesScreen: g, labels: map[string]string{"gba": "Game Boy Advance"}, counts: map[string]int{"gba": 139}, names: []string{"Game Boy Advance"}}
	begin := func() eventRun {
		r := startShelf(t, f.shelfFixture, shelfOptions{root: library.browse("gba")})
		go func() {
			for {
				select {
				case <-r.screen.fullFrames:
				case <-t.Context().Done():
					return
				}
			}
		}()
		return r
	}
	r := begin()
	var log []string // for a failure
	var pressed []okPress
	check := func() {
		for len(r.calls) > 0 {
			call := <-r.calls
			at := slices.IndexFunc(pressed, func(ok okPress) bool { return ok.sawFile(fonts, bold, call) })
			if at < 0 {
				t.Fatalf("%q was not under the focus at any of %d OKs\n%s", call, len(pressed), strings.Join(log, "\n"))
			}
			if pressed = pressed[at+1:]; strings.HasPrefix(call, "launch") {
				launches++
			} else {
				choices++
			}
		}
	}
	press := func(kind input.Kind, repeat bool) {
		moved := len(r.actions) > 0
		if kind == input.OK && !moved {
			// The loop takes the second only after it has drawn the keys before.
			r.actions <- input.Action{}
			r.actions <- input.Action{}
			for range 25 {
				if moved = len(r.actions) > 0; !moved {
					break
				}
				time.Sleep(time.Millisecond)
			}
		}
		// The picture and the time have to belong together.
		for {
			shown := r.screen.Shown()
			screen := r.screen.Snapshot(display.Bounds())
			action := input.Action{Kind: kind, Repeat: repeat, At: time.Now()}
			if r.screen.Shown() == shown {
				if kind == input.OK {
					pressed = append(pressed, okPress{screen, moved})
				}
				r.actions <- action
				return
			}
		}
	}
	// taken waits until the loop has drawn the keys before.
	taken := func() {
		for range 2 {
			r.actions <- input.Action{}
		}
		for len(r.actions) > 0 && len(r.done) == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	// settled waits for the answers too, however slow this computer is. A category
	// rests for a while before its games are asked for.
	settled := func() {
		for still := 0; still < 8 && len(r.done) == 0; still++ {
			shown := r.screen.Shown()
			time.Sleep(theme.GameGroupWait / 6)
			if taken(); r.screen.Shown() != shown || f.gate.Load() == nil && f.asking.Load() > 0 {
				still = -1
			}
		}
	}
	// hold keeps back the answers from now on.
	hold := func() {
		if f.gate.Load() == nil {
			gate := make(chan struct{})
			f.gate.Store(&gate)
		}
	}
	arrows := []input.Kind{input.Right, input.Right, input.Down, input.Down, input.Left, input.Up, input.Up}
	release := func() {
		if gate := f.gate.Swap(nil); gate != nil {
			close(*gate)
		}
	}
	defer release()
	for range steps {
		step := random.IntN(20)
		log = append(log, fmt.Sprint(step))
		switch {
		case step < 8:
			press(arrows[random.IntN(len(arrows))], random.IntN(4) == 0)
		case step < 14:
			press(input.OK, random.IntN(8) == 0)
		case step < 15:
			press(input.Back, false)
		case step < 16:
			hold()
		case step < 17:
			refuse := random.IntN(3) == 0
			f.change(func(s *groupState) {
				if s.refuse = nil; refuse {
					s.refuse = errOffline
				}
				if random.IntN(4) == 0 {
					s.epoch++
				}
			})
		case step < 18:
			release()
		case step < 19:
			// Start, and then to the versions and back before the answers come.
			release()
			settled()
			press(input.OK, false)
			taken()
			hold()
			for _, kind := range []input.Kind{input.Up, input.OK, input.Back, input.OK, input.Back} {
				press(kind, false)
				taken()
			}
		default:
			// The way from a list to another version, which single keys seldom find.
			release()
			for _, kind := range []input.Kind{input.OK, input.OK, input.Up, input.OK, input.Down, input.OK} {
				settled()
				press(kind, false)
			}
		}
		switch random.IntN(3) {
		case 0:
			taken()
		case 1:
			settled()
		}
		check()
		select {
		case err := <-r.done:
			if err != nil {
				t.Fatal(err)
			}
			release()
			pressed = nil
			r = begin()
		default:
		}
	}
	release()
	f.change(func(s *groupState) { s.refuse = nil })
	r.actions <- input.Action{Kind: input.Home}
	select {
	case err := <-r.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still on a page")
	}
	check()
	return launches, choices
}
