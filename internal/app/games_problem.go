package app

import (
	"context"
	"errors"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// remedy is what the player can do about a problem.
type remedy int

const (
	noRemedy remedy = iota
	tryAgain
	toGame
	toGames
	fromSave
	otherPoints
	aboutAccess
	pairHost
)

// problem is an error in the words of the TV. Raw errors stay behind it.
type problem struct {
	headline, text string
	more           string // a second hint, in small letters
	remedies       []remedy
	cause          error
}

func (p *problem) Error() string { return p.headline + ". " + p.text }
func (p *problem) Unwrap() error { return p.cause }

type knownProblem struct {
	cause error
	problem
}

// startProblems are for a game, from its page or from a checkpoint.
var startProblems = []knownProblem{
	{games.ErrCatalogOffline, problem{headline: "The games service does not answer", text: "Check that gaming is on in Iglo-OS. Then try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrSessionBusy, problem{headline: "Another game is still open", text: "Close it on the other screen. If it was yours, wait a moment and try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrBusy, problem{headline: "The last game is still closing", text: "Wait a few seconds and try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrGameMissing, problem{headline: "This game is no longer there", text: "Its file has left the library. Nothing was started.", remedies: []remedy{toGames}}},
	{games.ErrUnsupportedConsole, problem{headline: "This console cannot start games yet", text: "You can look at its games. Playing them comes later.", remedies: []remedy{toGames}}},
	{games.ErrCoreMissing, problem{headline: "The emulator is missing", text: "The games service has none for this console. Add it there, then try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrTVToken, problem{headline: "This TV has no access any more", text: "The games service does not accept this TV.", remedies: []remedy{aboutAccess, toGame}}},
	{games.ErrUnavailable, problem{headline: "Moonlight is missing on this TV", text: "It brings the picture of the game. Install Moonlight Qt, then try again.", remedies: []remedy{tryAgain, toGame}}},
	{errNoStreamHost, problem{headline: "This TV has no streaming host", text: "Add its address to the settings of Iglo Home. Then start Iglo Home again.", remedies: []remedy{toGame}}},
	{games.ErrStreamStopped, problem{headline: "The game stopped by itself", text: "Moonlight ended with an error. Try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrNoPicture, problem{headline: "The picture did not come", text: "Moonlight could not open the game. Try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrHostOffline, problem{headline: "The streaming host does not answer", text: "Start gaming in Iglo-OS. Then try again.", remedies: []remedy{tryAgain, toGame}}},
	{games.ErrNotPaired, problem{headline: "The streaming host does not know this TV", text: "Pair this TV with it once. Then the game can start.", remedies: []remedy{pairHost, toGame}}},
	{games.ErrCheckpointMissing, problem{headline: "This checkpoint is no longer there", text: "Start from another one, or from your save in the game.", remedies: []remedy{otherPoints, fromSave}}},
	{games.ErrCheckpointOld, problem{headline: "This checkpoint does not fit any more", text: "It was made with another version of the emulator. Start from your save in the game.", remedies: []remedy{fromSave, otherPoints}}},
}

var strangeAnswer = problem{headline: "The games service gave a strange answer", text: "Try again. If it stays, update the games service or Iglo Home.", remedies: []remedy{tryAgain, toGame}}

// appProblems are for the list of Wolf apps and for one of them.
var appProblems = []knownProblem{
	{games.ErrHostOffline, problem{headline: "Wolf does not answer", text: "Start gaming in Iglo-OS, then refresh.", more: "Still nothing? Check the Wolf address in the settings of Iglo Home."}},
	{games.ErrListLate, problem{headline: "Wolf took too long", text: "No list came in 40 seconds. Try again in a moment."}},
	{games.ErrBusy, problem{headline: "Moonlight is still busy", text: "It closes the last app. Wait a few seconds, then refresh."}},
	{games.ErrUnavailable, problem{headline: "Moonlight is missing on this TV", text: "It brings the picture of the apps. Install Moonlight Qt, then refresh."}},
	{games.ErrStreamStopped, problem{headline: "The app stopped by itself", text: "Moonlight ended with an error."}},
	{games.ErrNoPicture, problem{headline: "The picture did not come", text: "Moonlight could not open the app."}},
	// Wolf pauses only the stream, and Moonlight then resumes the same app. Checked
	// on 2027-01-01 against src/moonlight-server/control/control.cpp of Wolf.
	{games.ErrLost, problem{headline: "The connection was lost", text: "The app may still be open. Start it again to go on."}},
	{games.ErrNotPaired, problem{headline: "Wolf does not know this TV", text: "Pair this TV with it once. Then the app can start."}},
}

var strangeList = problem{headline: "This TV cannot read the list", text: "Refresh. If it stays, update Iglo Home or Wolf."}

var pairProblems = []knownProblem{
	{games.ErrPINExpired, problem{headline: "This PIN has expired", text: "A PIN works for 3 minutes. Take a new one and type it in Iglo-OS."}},
	{games.ErrHostOffline, problem{headline: "Wolf does not answer", text: "Start gaming in Iglo-OS. Then try again."}},
	{games.ErrBusy, problem{headline: "Moonlight is still busy", text: "Wait a few seconds and try again."}},
	{games.ErrUnavailable, problem{headline: "Moonlight is missing on this TV", text: "It pairs this TV. Install Moonlight Qt, then try again."}},
}

var pairRefused = problem{headline: "Pairing did not work", text: "The PIN was not right, or the pairing was stopped in Iglo-OS. Try it with a new PIN."}

func appProblem(cause error) problem {
	for _, p := range appProblems {
		if p.cause == cause {
			return p.problem
		}
	}
	return strangeList
}

var errNoStreamHost = errors.New("no streaming host in the settings")

// tell puts an error in words. What is no failure of the games passes as it is.
func tell(err error, known []knownProblem, other problem) error {
	var page openPage
	var told *problem
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, errReturnHome) || errors.Is(err, errToGame) || errors.Is(err, display.ErrRestore) ||
		errors.As(err, &page) || errors.As(err, &told) {
		return err
	}
	for _, p := range known {
		if errors.Is(err, p.cause) {
			other = p.problem
			break
		}
	}
	other.cause = err
	return &other
}

var remedyItems = map[remedy]gamepage.Item{
	tryAgain:    {Icon: gamescene.RefreshIcon, Name: "Try again", Detail: "Start it once more"},
	toGame:      {Icon: gamescene.StartIcon, Name: "Back to the game", Detail: "Choose another start"},
	toGames:     {Name: "Other games", Detail: "Back to the list"}, // with the icon of the console
	fromSave:    {Icon: gamescene.StartIcon, Name: "Start from your save", Detail: "Your in-game save"},
	aboutAccess: {Icon: gamescene.KeyIcon, Name: "What to do", Detail: "How this TV gets access"},
	pairHost:    {Icon: gamescene.KeyIcon, Name: "Pair this TV", Detail: "Do this once"},
	otherPoints: {Icon: gamescene.CheckpointsIcon, Name: "Other checkpoints", Detail: "Back to the list"},
}

// problemPage tells why a game did not start. It stands over the page of that
// start, which is the one that Back returns to.
func (p *gamePage) problemPage(told *problem, start *gameStart) catalogPage {
	state := gamepage.State{Subject: p.Subject, EventSave: p.EventSave, Problem: &gamepage.Problem{Headline: told.headline, Text: told.text, Back: "To the game"}}
	if p.listed() {
		state.Problem.Back = "To the checkpoints"
	}
	page := catalogPage{game: &gamePage{State: state, visit: p.visit}}
	for _, fix := range told.remedies {
		item, known := remedyItems[fix]
		if !known {
			continue
		}
		switch {
		case fix == toGames:
			item.Icon = p.Look.Place.Icon()
		case fix == fromSave && p.EventSave:
			item.Detail = "The event save"
		}
		item.Action = item.Name
		page.putStart(item.Name, item, start)
		page.entries[len(page.entries)-1].remedy = fix
	}
	return page
}
