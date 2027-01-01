package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// pairing makes one host know this TV. All its pages stand in the same place:
// the steps, the PIN, and how it went when it did not work.
type pairing struct {
	g    gamesScreen
	host games.Host
}

func (p pairing) page(words gamepage.Words) catalogPage {
	g := p.g
	g.visit = nil // the page of a game has a scene of its own
	if p.host == games.GameHost {
		words.Meta = "Streaming host"
	}
	page := g.wolfWords(words)
	if p.host == games.GameHost {
		page.title, page.game.Subject.Title, page.game.Subject.Console = "Pairing", "Pairing", "Pairing"
	}
	return page
}

// ownSetup says that the host has no page in Iglo-OS. Its own setup takes the
// PIN.
func (p pairing) ownSetup() bool { return p.host == games.GameHost && !p.g.client.OneHost() }

// steps is the page before the PIN.
func (p pairing) steps(before string) catalogPage {
	words := gamepage.Words{Heading: "Pair this TV with Wolf", Text: "You do this once. After that Wolf knows this TV.",
		Steps: []string{"Open Iglo-OS on a phone or computer.", "Go to Gaming, to Pair a device.", "Show the PIN here, and type it there."}}
	if p.ownSetup() {
		words.Heading, words.Text = "Pair this TV for games", "You do this once. After that the streaming host knows this TV."
		words.Steps = []string{"Open the setup of the streaming host.", "Let it wait for a new device.", "Show the PIN here, and type it there."}
	}
	if before != "" {
		words.Text = before
	}
	return p.offers(p.page(words), "Show the PIN")
}

// offers adds the button that asks for a PIN.
func (p pairing) offers(page catalogPage, name string) catalogPage {
	icon := gamescene.ArrowIcon
	if name == "Try again" {
		icon = gamescene.RefreshIcon
	}
	page.put("pair", gamepage.Item{Icon: icon, Name: name, Action: name}, p.run)
	return page
}

func (p pairing) name() string {
	if p.host == games.GameHost {
		return "the streaming host"
	}
	return "Wolf"
}

func (p pairing) short() string {
	if p.host == games.GameHost {
		return "it"
	}
	return "Wolf"
}

const pairStopped = "You stopped the pairing. This TV is not paired yet."

// errPairStopped is the player who left the PIN. It may have worked by then.
var errPairStopped = errors.New("the pairing was stopped")

// run pairs beside the page, because Moonlight does not need the screen.
func (p pairing) run(context.Context, <-chan input.Action) error {
	news := make(chan catalogPage, 1)
	looking := p.page(gamepage.Words{Heading: "Looking for " + p.name(), Text: "The PIN shows as soon as " + p.short() + " answers.", Back: "Cancel"})
	looking.news = news
	looking.leave = func() error { // nobody saw a PIN, so nothing is paired
		page := p.steps(pairStopped)
		return openPage{replace: true, ready: true, show: &page, loader: stays(page)}
	}
	return openPage{replace: true, wait: waitBack, show: &looking, loader: func(ctx context.Context) (catalogPage, error) {
		return p.pair(ctx, news)
	}}
}

func stays(page catalogPage) catalogLoader {
	return func(context.Context) (catalogPage, error) { return page, nil }
}

func (p pairing) pair(ctx context.Context, news chan catalogPage) (catalogPage, error) {
	// The settings can be on screen for a long time. Only the last page waits for
	// them, and never the pairing. There is room for one page.
	var turn sync.Mutex
	tell := func(ctx context.Context, page catalogPage) {
		turn.Lock()
		defer turn.Unlock()
		if ctx.Err() != nil {
			return
		}
		select {
		case <-news:
		default:
		}
		news <- page
	}
	p.g.client.Settle(ctx) // an earlier command may still be ending
	waiting, typed := context.WithCancel(ctx)
	defer typed()
	err := p.g.client.Pair(ctx, p.host, games.PairSteps{
		Waits: func(pin string, until time.Time) {
			tell(ctx, p.pinPage(pin, "The PIN works until "+until.Format(theme.ClockFormat)+"."))
			go func() {
				select {
				case <-time.After(time.Until(until) - theme.GamePINSoon):
					tell(waiting, p.pinPage(pin, "Less than half a minute left."))
				case <-waiting.Done():
				}
			}()
		},
		Over: func() {
			typed()
			tell(ctx, p.checking())
		},
	})
	typed()
	if err != nil && !errors.Is(err, games.ErrPINExpired) {
		return p.failed(err)
	}
	tell(ctx, p.checking())
	return p.proof(ctx, err)
}

// pinPage is on screen until somebody types the PIN. Only the host can say if
// that has happened when the player leaves.
func (p pairing) pinPage(pin, until string) catalogPage {
	words := gamepage.Words{Meta: "Pair this TV with Wolf", Heading: "Type this PIN in Iglo-OS", PIN: pin, Text: until, Back: "Cancel",
		Steps: []string{"Open Gaming and find Pair a device.", "Look for this TV in the list.", "Type the PIN and press Pair."}}
	if p.ownSetup() {
		words.Heading = "Type this PIN at the host"
		words.Steps = []string{"Open the setup of the streaming host.", "Look for a new device.", "Type the PIN there."}
	}
	page := p.page(words)
	page.leave = func() error { return p.check(errPairStopped) }
	return page
}

func (p pairing) checking() catalogPage {
	return p.page(gamepage.Words{Heading: "Checking with " + p.name(), Text: "This can take up to 40 seconds.", Back: "Cancel"})
}

// check asks the host if it knows this TV. why is what ended the PIN.
func (p pairing) check(why error) error {
	checking := p.checking()
	return openPage{replace: true, wait: waitBack, show: &checking, loader: func(ctx context.Context) (catalogPage, error) {
		return p.proof(ctx, why)
	}}
}

func (p pairing) proof(ctx context.Context, why error) (catalogPage, error) {
	p.g.client.Settle(ctx)
	apps, err := p.g.client.Paired(ctx, p.host)
	switch {
	case ctx.Err() != nil:
		return catalogPage{}, ctx.Err()
	case err == nil:
		return p.done(apps), nil
	case !errors.Is(err, games.ErrNotPaired):
		return p.unsure(why), nil
	case why == errPairStopped:
		return p.steps(pairStopped), nil
	case why != nil:
		err = why
	}
	return p.failed(err)
}

func (p pairing) unsure(why error) catalogPage {
	page := p.page(gamepage.Words{Heading: "This TV could not check the pairing", Text: "It may have worked. Check again in a moment."})
	page.put("check", gamepage.Item{Icon: gamescene.RefreshIcon, Name: "Check again", Action: "Check again"}, func(context.Context, <-chan input.Action) error {
		return p.check(why)
	})
	return page
}

// failed says why there is no pairing. An error that is none of the games
// passes as it is.
func (p pairing) failed(err error) (catalogPage, error) {
	var told *problem
	if !errors.As(tell(err, pairProblems, pairRefused), &told) {
		return catalogPage{}, err
	}
	words := gamepage.Words{Heading: told.headline, Text: told.text}
	name := "Try again"
	own := p.host == games.GameHost
	switch {
	case errors.Is(err, games.ErrPINExpired):
		if name = "Show a new PIN"; own {
			words.Text = "A PIN works for 3 minutes. Take a new one."
		}
	case errors.Is(err, games.ErrHostOffline):
		if own {
			words.Heading, words.Text = "The streaming host does not answer", "Check that it is on. Then try again."
		}
	case told.headline == pairRefused.headline:
		if name = "Show a new PIN"; own {
			words.Text = "The PIN was not right, or the pairing was stopped there. Try it with a new PIN."
		}
	}
	return p.offers(p.page(words), name), nil
}

// done goes on to the apps. A game only needs its page, which the player came
// from.
func (p pairing) done(apps []games.App) catalogPage {
	if p.host == games.GameHost {
		page := p.page(gamepage.Words{Heading: "This TV is paired", Text: "The streaming host knows this TV. Now the game can start."})
		page.put("game", gamepage.Item{Icon: gamescene.ArrowIcon, Name: "Back to the game", Action: "Back to the game"}, closePage)
		return page
	}
	page := p.g.appsPage(apps) // Wolf gave them just now
	page.refreshLoader = p.g.wolfApps
	return page
}

// iglooWords is a page about Games as a whole.
func (g gamesScreen) iglooWords(words gamepage.Words) catalogPage {
	g.visit = nil
	page := g.wolfWords(words)
	page.title = "Games"
	page.game.Subject.Title, page.game.Subject.Console = "", ""
	page.game.Subject.Look = gamescene.LookOf(gamescene.Igloo, gamescene.Page)
	return page
}

// noAccess says how this TV gets a token. start is for the first page of Games.
func (g gamesScreen) noAccess(err error, start bool) catalogPage {
	words := gamepage.Words{Meta: "Games service", Heading: "This TV has no access to the games", Text: "The games service does not accept the token of this TV.",
		Steps: []string{"Make a new TV token on the games service.", "Put it in the token file of this TV.", "Start Iglo Home again."}}
	if errors.Is(err, games.ErrNoToken) {
		words.Text = "Iglo Home has no token file that it can use."
		words.Steps[1] = "Put it in the token file, with mode 0600."
	}
	page := g.iglooWords(words)
	if !start {
		return page
	}
	page.put("refresh", gamepage.Item{Icon: gamescene.RefreshIcon, Name: "Refresh", Action: "Refresh"}, nil)
	page.entries[0].reload = true
	if g.client.HasWolfApps() {
		page.put("wolf", gamepage.Item{Icon: gamescene.AppsIcon, Name: wolfTitle, Action: "Show apps"}, nil)
		page.entries[1].open, page.entries[1].opening = g.wolfApps, g.wolfWaits()
	}
	return page
}

func (g gamesScreen) notSetUp() catalogPage {
	return g.iglooWords(gamepage.Words{Meta: "Games", Heading: "Games are not set up on this TV", Text: "Iglo Home needs one of these in its settings:", Dots: true,
		Steps: []string{"The games service, for your own library.", "A Wolf address, for its apps."}})
}
