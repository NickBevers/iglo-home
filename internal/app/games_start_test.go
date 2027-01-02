package app

import (
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// headed looks for the bold name on the card that starts.
func (r eventRun) headed(name string) bool {
	bold, err := text.NewBold()
	if err != nil {
		r.t.Fatal(err)
	}
	return written(bold, theme.EventLabelSize+2, r.screen.Snapshot(image.Rect(0, 0, theme.Width, theme.Height)),
		theme.GamePageCards, theme.GamePageCards+theme.EventCardHeight, theme.Left+theme.EventCardTextLeft, theme.Text, name)
}

// problem looks for the headline on the page of a start that failed.
func (r eventRun) problem(headline string) bool {
	bold, err := text.NewBold()
	if err != nil {
		r.t.Fatal(err)
	}
	return written(bold, theme.GameProblemSize, r.screen.Snapshot(image.Rect(0, 0, theme.Width, theme.Height)),
		theme.EventMetaY, theme.GamePageCards+theme.GamePageRow, theme.Left, theme.Pending, headline)
}

func (r eventRun) waitProblem(headline string) {
	r.t.Helper()
	waitFor(r.t, headline, func() bool { return r.problem(headline) })
	r.tap()
}

func (r eventRun) detailed(detail string) bool {
	return r.writtenAt(theme.GamePageCards, theme.GamePageCards+theme.EventCardHeight, theme.Left+theme.EventCardTextLeft, theme.EventMuted, detail)
}

func (r eventRun) waitHeaded(name string) {
	r.t.Helper()
	waitFor(r.t, name, func() bool { return r.headed(name) })
}

// The page goes on while the service prepares the game: its scene moves, its
// words follow the time, and Back ends it at once.
func TestStartKeepsThePageAlive(t *testing.T) {
	f := fullExtras()
	f.gate, f.released = make(chan struct{}), make(chan string, 4)
	r := startVisit(t, f, f, visitOptions{animated: true})
	r.page(input.OK)
	r.expect("checkpoints")
	r.startCard(inGame)
	r.rests()
	second := image.Rect(theme.Left+theme.EventCardWidth+theme.EventCardGap+theme.EventCardTextLeft, theme.GamePageCards, theme.Right, theme.GamePageCards+theme.EventCardHeight)
	cards := r.screen.Snapshot(second)
	began := time.Now()
	r.ok()
	r.expect("launch g auto ")
	r.waitHeaded("Starting")
	waitFor(t, "the other cards to leave", func() bool {
		now := r.screen.Snapshot(second)
		return now.RGBAAt(theme.Right-40, theme.GamePageCards+40) != cards.RGBAAt(theme.Right-40, theme.GamePageCards+40)
	})
	if took := time.Since(began); took > time.Second {
		t.Error("the cards left after", took)
	}
	parts := r.shown.parts.Load()
	for range 10 {
		r.clock.Add(int64(theme.EventFrame))
		time.Sleep(theme.EventFrame)
	}
	r.waitHeaded("Getting your game ready")
	if took := time.Since(began); took < theme.GameStartWait {
		t.Error("the words changed after", took)
	}
	if !r.detailed(inGame) {
		t.Error("the card lost its save")
	}
	if moved := r.shown.parts.Load() - parts; moved < 5 {
		t.Errorf("the scene moved %d times", moved)
	}
	time.Sleep(theme.GameStartSlow - time.Since(began))
	r.waitHeaded("This takes longer than usual")
	if !r.detailed("You can wait, or press Back") {
		t.Error("no advice")
	}
	r.actions <- input.Action{Kind: input.Back}
	r.startCard(inGame)
	const said = "Cancelled. The game did not start."
	saying := func() bool {
		return r.writtenIn(theme.SummarySize, theme.EventMetaY, theme.GamePageCards, theme.Left, theme.EventNote, said)
	}
	waitFor(t, said, saying)
	r.expect("checkpoints")
	r.rests()
	if !saying() {
		t.Error("an answer took the line away")
	}
	r.tap(input.Right)
	waitFor(t, "the line to go", func() bool { return !saying() })
	close(f.gate)
	assertReceived(t, f.released, "prepared")
	r.finishAll()
}

// rests is rest for a page whose scene moves.
func (r eventRun) rests() {
	r.t.Helper()
	time.Sleep(300 * time.Millisecond)
	r.tap()
}

// While the game before it goes, the card says so and then goes on.
func TestStartTellsThatTheLastGameCloses(t *testing.T) {
	f := fullExtras()
	f.released = make(chan string)
	r := startVisit(t, f, f, visitOptions{})
	r.page(input.OK)
	r.expect("checkpoints")
	r.rest()
	r.ok()
	r.expect("launch g auto ", "checkpoints") // the game ends at once
	r.startCard(inGame)                       // OK does nothing before that
	r.rest()
	r.ok()
	r.waitHeaded("Closing the last game first")
	if !r.detailed("Yours is next") {
		t.Error("the detail is gone")
	}
	assertReceived(t, f.released, "prepared")
	r.expect("launch g auto ")
	assertReceived(t, f.released, "prepared")
	r.finishAll()
}

// What the page looked for can arrive while a game starts. It must not bring
// the cards back or take the start away.
func TestAnswerDuringAStartWaits(t *testing.T) {
	f := holdExtras(fullExtras())
	f.extrasFixture.gate, f.released = make(chan struct{}), make(chan string, 4)
	r := startVisit(t, f, f.extrasFixture, visitOptions{})
	r.ok()
	r.startCard(inGame)
	r.ok()
	r.expect("checkpoints", "launch g auto ")
	r.waitHeaded("Starting")
	close(f.open)
	time.Sleep(200 * time.Millisecond)
	if !r.headed("Starting") {
		t.Fatal("the answer replaced the page")
	}
	close(f.extrasFixture.gate)
	assertReceived(t, f.released, "prepared")
	r.startCard(inGame)
	r.finishAll()
}

// Every way out before the picture cancels exactly one reservation.
func TestLeavingAStartCancelsIt(t *testing.T) {
	for name, leave := range map[string]func(r eventRun){
		"home":     func(r eventRun) { r.actions <- input.Action{Kind: input.Home} },
		"no input": func(r eventRun) { close(r.actions) },
	} {
		t.Run(name, func(t *testing.T) {
			f := fullExtras()
			f.gate, f.released = make(chan struct{}), make(chan string, 4)
			r := startVisit(t, f, f, visitOptions{})
			r.page(input.OK)
			r.expect("checkpoints")
			r.rest()
			r.ok()
			r.expect("launch g auto ")
			leave(r)
			<-r.home
			close(f.gate)
			assertReceived(t, f.released, "prepared")
			time.Sleep(50 * time.Millisecond)
			if len(f.released) != 0 {
				t.Error("cancelled twice")
			}
		})
	}
}
