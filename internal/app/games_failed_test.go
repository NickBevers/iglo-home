package app

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// Why a game did not start takes the place of its cards, with what to do now.
// Try again has the focus and starts the same thing.
func TestFailedStartShowsTheWayOut(t *testing.T) {
	const start, point = "launch g auto ", "launch g auto p1"
	for name, tc := range map[string]struct {
		points   bool // from the list of checkpoints
		row      int  // of that list
		event    bool
		cause    error
		headline string
		keys     []input.Kind
		sends    string
		rows     bool // ends on the checkpoints
		list     bool // ends on the games
	}{
		"again":                  {cause: games.ErrSessionBusy, headline: "Another game is still open", keys: []input.Kind{input.OK}, sends: start},
		"again, event save":      {event: true, cause: games.ErrSessionBusy, headline: "Another game is still open", keys: []input.Kind{input.OK}, sends: start + " event"},
		"again, latest":          {points: true, cause: games.ErrCatalogOffline, headline: "The games service does not answer", keys: []input.Kind{input.OK}, sends: point, rows: true},
		"again, checkpoint":      {points: true, row: 1, cause: games.ErrCatalogOffline, headline: "The games service does not answer", keys: []input.Kind{input.OK}, sends: "launch g auto p2", rows: true},
		"to the game":            {cause: games.ErrSessionBusy, headline: "Another game is still open", keys: []input.Kind{input.Right, input.OK}},
		"checkpoint to the game": {points: true, cause: games.ErrSessionBusy, headline: "Another game is still open", keys: []input.Kind{input.Right, input.OK}},
		"back":                   {cause: games.ErrSessionBusy, headline: "Another game is still open", keys: []input.Kind{input.Back}},
		"back to the rows":       {points: true, cause: games.ErrSessionBusy, headline: "Another game is still open", keys: []input.Kind{input.Back}, rows: true},
		"other games":            {cause: games.ErrGameMissing, headline: "This game is no longer there", keys: []input.Kind{input.OK}, list: true},
		"other games from a row": {points: true, cause: games.ErrGameMissing, headline: "This game is no longer there", keys: []input.Kind{input.OK}, list: true},
		"other checkpoints":      {points: true, cause: games.ErrCheckpointMissing, headline: "This checkpoint is no longer there", keys: []input.Kind{input.OK}, rows: true},
		"from the save":          {points: true, cause: games.ErrCheckpointMissing, headline: "This checkpoint is no longer there", keys: []input.Kind{input.Right, input.OK}, sends: start},
		"old checkpoint":         {points: true, cause: games.ErrCheckpointOld, headline: "This checkpoint does not fit any more", keys: []input.Kind{input.OK}, sends: start},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testLive()
			f.streams = make(chan struct{}, 10)
			f.starts = tc.cause
			r := startVisit(t, f, f.extrasFixture, visitOptions{})
			r.page(input.OK)
			r.startCard(inGame)
			r.rest()
			sent := start
			if tc.event {
				r.tap(input.Right, input.Right)
				r.turn(input.OK)
				r.startCard(inEvent)
				r.rest()
				r.expect("points event")
				sent += " event"
			}
			if tc.points {
				r.tap(input.Right)
				r.turn(input.OK)
				r.rest()
				r.focusOnRow(0)
				if sent = point; tc.row > 0 {
					r.tap(input.Down)
					r.focusOnRow(1)
					sent = "launch g auto p2"
				}
			}
			r.ok()
			early := time.Now()
			r.expect(sent)
			r.waitProblem(tc.headline)
			r.rest()
			r.actions <- input.Action{Kind: input.OK, At: early} // meant the page before
			r.quiet()
			f.set(func(s *liveState) { s.starts = nil })
			for _, key := range tc.keys {
				if key == input.OK {
					r.ok()
					r.rest()
				} else {
					r.tap(key)
				}
			}
			if tc.sends != "" {
				r.expect(tc.sends)
			}
			switch {
			case tc.rows:
				r.focusOnRow(tc.row)
			case tc.list:
				r.rest()
				r.actions <- input.Action{Kind: input.Back}
				r.left(false)
				return
			case tc.event:
				r.expect("points event")
				r.startCard(inEvent)
			default:
				r.startCard(inGame)
			}
			r.rest()
			if r.problem(tc.headline) {
				t.Error("the old problem stays")
			}
			r.quiet()
			r.finishAll()
		})
	}
}

// Try again can fail once more, for another reason. The page of the game itself
// keeps nothing of it.
func TestFailedStartTwice(t *testing.T) {
	f := testLive()
	f.starts = games.ErrSessionBusy
	r := startVisit(t, f, f.extrasFixture, visitOptions{animated: true})
	r.page(input.OK)
	r.startCard(inGame)
	r.rests()
	text := image.Rect(theme.Left, theme.EventMetaY, theme.Left+theme.EventTextWidth, theme.GamePageCards)
	plain := r.screen.Snapshot(text)
	r.ok()
	r.expect("launch g auto ")
	r.waitProblem("Another game is still open")
	f.set(func(s *liveState) { s.starts = games.ErrTVToken })
	r.rests()
	r.ok()
	r.expect("launch g auto ")
	r.waitProblem("This TV has no access any more")
	r.rests()
	r.actions <- input.Action{Kind: input.Back}
	r.startCard(inGame)
	r.rests()
	if !slices.Equal(r.screen.Snapshot(text).Pix, plain.Pix) {
		t.Error("the page of the game is not as before")
	}
	r.finishAll()
}

// These problems have a page of their own with the steps to take. Back leads
// from there to the page of the start.
func TestFailedStartNeedsSteps(t *testing.T) {
	for name, tc := range map[string]struct {
		cause           error
		headline, title string
	}{
		"access":  {games.ErrTVToken, "This TV has no access any more", "This TV has no"},
		"pairing": {games.ErrNotPaired, "The streaming host does not know this TV", "Pair this TV with Wolf"},
	} {
		t.Run(name, func(t *testing.T) {
			f := testLive()
			f.starts = tc.cause
			r := startVisit(t, f, f.extrasFixture, visitOptions{})
			r.page(input.OK)
			r.startCard(inGame)
			r.rest()
			r.ok()
			r.expect("launch g auto ")
			r.waitProblem(tc.headline)
			r.rest()
			r.ok()
			wolfRun{eventRun: r}.wait(tc.title)
			r.quiet()
			r.actions <- input.Action{Kind: input.Back}
			r.startCard(inGame)
			r.rest()
			f.set(func(s *liveState) { s.starts = nil })
			r.ok()
			r.expect("launch g auto ")
			r.finishAll()
		})
	}
}
