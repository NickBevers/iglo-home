package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// pairing makes one host know this TV. All its pages stand in the same place:
// the steps, then Moonlight with the PIN, then how it went.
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

// steps is the page before the PIN. The PIN itself is a page of Moonlight.
func (p pairing) steps(before string) catalogPage {
	words := gamepage.Words{Heading: "Pair this TV with Wolf", Text: "You do this once. After that Wolf knows this TV.",
		Steps: []string{"Open Iglo-OS on a phone or computer.", "Go to Gaming, to Pair a device.", "Moonlight shows the PIN here. Type it there."}}
	if p.host == games.GameHost && !p.g.client.OneHost() {
		// This one has no page in Iglo-OS. Its own setup takes the PIN.
		words.Heading, words.Text = "Pair this TV for games", "You do this once. After that the streaming host knows this TV."
		words.Steps = []string{"Open the setup of the streaming host.", "Let it wait for a new device.", "Moonlight shows the PIN here. Type it there."}
	}
	words.Steps = append(words.Steps, "Moonlight says that it worked. Press OK.")
	if before != "" {
		words.Text = before
	}
	return p.offers(p.page(words), "Show the PIN")
}

// offers adds the button that gives the screen to Moonlight.
func (p pairing) offers(page catalogPage, name string) catalogPage {
	during := p.page(gamepage.Words{Heading: "Looking for " + p.name(), Text: "The PIN shows as soon as " + p.short() + " answers.", Back: "Cancel"})
	icon := gamescene.ArrowIcon
	if name == "Try again" {
		icon = gamescene.RefreshIcon
	}
	page.put("pair", gamepage.Item{Icon: icon, Name: name, Action: name}, p.run)
	page.entries[0].during = &during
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

func (p pairing) run(ctx context.Context, actions <-chan input.Action) error {
	stopped := false
	err := withMoonlight(ctx, actions, true, func(session context.Context, _ func()) error {
		err := p.g.client.Pair(session, p.host)
		stopped = session.Err() != nil
		return err
	})
	if errors.Is(err, errReturnHome) || ctx.Err() != nil {
		return err
	}
	if err != nil {
		page, tellErr := p.failed(err)
		if tellErr != nil {
			return tellErr
		}
		return openPage{replace: true, ready: true, show: &page, loader: func(context.Context) (catalogPage, error) { return page, nil }}
	}
	return p.check(stopped)
}

// check asks the host if it knows this TV. The player may have stopped
// Moonlight after it was done, so only the host can say.
func (p pairing) check(stopped bool) error {
	checking := p.page(gamepage.Words{Heading: "Checking with " + p.name(), Text: "This can take up to 40 seconds.", Back: "Cancel"})
	return openPage{replace: true, wait: waitBack, show: &checking, loader: func(ctx context.Context) (catalogPage, error) {
		apps, err := p.g.client.Paired(ctx, p.host)
		switch {
		case ctx.Err() != nil:
			return catalogPage{}, ctx.Err()
		case err == nil:
			return p.done(apps), nil
		case !errors.Is(err, games.ErrNotPaired):
			return p.unsure(stopped), nil
		case stopped:
			return p.steps("You stopped the pairing. This TV is not paired yet."), nil
		}
		return p.failed(err)
	}}
}

func (p pairing) unsure(stopped bool) catalogPage {
	page := p.page(gamepage.Words{Heading: "This TV could not check the pairing", Text: "It may have worked. Check again in a moment."})
	page.put("check", gamepage.Item{Icon: gamescene.RefreshIcon, Name: "Check again", Action: "Check again"}, func(context.Context, <-chan input.Action) error {
		return p.check(stopped)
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

func (p pairing) done(apps []games.App) catalogPage {
	words := gamepage.Words{Heading: "This TV is paired", Text: "The streaming host knows this TV. Now the game can start."}
	if p.host == games.GameHost {
		page := p.page(words)
		page.put("game", gamepage.Item{Icon: gamescene.ArrowIcon, Name: "Back to the game", Action: "Back to the game"}, closePage)
		return page
	}
	switch len(apps) {
	case 0:
		words.Text = "Wolf has no apps yet."
	case 1:
		words.Text = "Wolf has 1 app for you."
	default:
		words.Text = fmt.Sprintf("Wolf has %d apps for you.", len(apps))
	}
	page := p.page(words)
	page.put("apps", gamepage.Item{Icon: gamescene.ArrowIcon, Name: "Show the apps", Action: "Show the apps"}, func(context.Context, <-chan input.Action) error {
		list := p.g.appsPage(apps) // Wolf gave them a moment ago
		return openPage{replace: true, ready: true, show: &list, loader: p.g.wolfApps}
	})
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
