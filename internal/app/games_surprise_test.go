package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
)

func (f groupFixture) randoms() (count int) {
	for _, call := range f.requests() {
		if strings.HasPrefix(call, "random ") {
			count++
		}
	}
	return count
}

func TestSurpriseOpensAGameAndStartsNothing(t *testing.T) {
	f := testGroups(60, 20)
	f.random = []string{"one", "one", "two"}
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Right)
	f.requested(t, "platform/")
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.expect("open one")
	r.quiet()
	r.rest()
	r.turn(input.Back)
	r.rest()
	r.turn(input.OK) // the button still has the focus, and the same game does not come twice
	r.expect("open two")
	r.rest()
	r.turn(input.Back)
	r.rest()
	r.tap(input.Down, input.Down)
	r.selects("platform0")
	r.turn(input.Back)
	if !slices.Contains(f.requests(), "random gba platform") || f.randoms() != 3 {
		t.Errorf("requests: %q", f.requests())
	}
	r.finish()
}

// A player who went on does not get a page in the way.
func TestSurpriseGivesWay(t *testing.T) {
	for name, key := range map[string]input.Kind{"arrow": input.Down, "still": input.Left, "header": input.Up} {
		t.Run(name, func(t *testing.T) {
			f := testGroups(60, 20)
			f.random = []string{"one"}
			hold := make(chan struct{})
			f.holdRandom = hold
			r := startGroups(t, f)
			r.rest()
			r.tap(input.Up, input.OK, input.OK, input.OK)
			waitFor(t, "what it does", func() bool { return r.tells("Looking for a game") })
			f.requested(t, "random gba all")
			r.tap(key)
			waitFor(t, "the count", func() bool { return r.tells("60 games") })
			close(hold)
			r.quiet()
			if f.randoms() != 1 {
				t.Error("each OK asked again")
			}
			if key == input.Up {
				r.tap(input.Back) // out of the header
			}
			r.finish()
		})
	}
}

func TestSurpriseWithoutAnswer(t *testing.T) {
	f := testGroups(60, 20)
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Up, input.OK)
	waitFor(t, "the reason", func() bool { return r.tells(games.ErrGameMissing.Error()) })
	r.quiet()
	r.finish()
}

func TestSurpriseWithOneCategory(t *testing.T) {
	f := testGroups(9)
	f.random = []string{"one"}
	r := startGroups(t, f)
	r.rest()
	r.tap(input.Up)
	r.turn(input.OK)
	r.expect("open one")
	r.rest()
	r.turn(input.Back)
	r.rest()
	r.tap(input.Down)
	r.selects("all0")
	r.finish()
}

func (r eventRun) hold(key input.Kind, repeats int) {
	r.t.Helper()
	r.tap(key)
	for range repeats {
		r.actions <- input.Action{Kind: key, Repeat: true}
		waitFor(r.t, "the key", func() bool { return len(r.actions) == 0 })
		time.Sleep(15 * time.Millisecond)
	}
	r.rest()
}

// Titles begin with another letter after each 30 games.
func TestHeldArrowGoesByLetter(t *testing.T) {
	f := testGroups(200)
	r := startGroups(t, f)
	r.rest()
	r.hold(input.Down, 8) // eight rows and then a letter
	r.selects("all60")
	r.rest()
	r.hold(input.Down, 11)
	r.rest()
	r.selects("all150") // eight rows to 116, then 120 and 150
	r.rest()
	r.hold(input.Up, 11)
	r.selects("all60") // eight rows to 94, then 90 and 60
	r.finish()
}

func TestShortListGoesByRow(t *testing.T) {
	r := startGroups(t, testGroups(70))
	r.rest()
	r.hold(input.Down, 14) // more than there are rows, so a lost repeat does not matter
	r.selects("all63")
	r.finish()
}
