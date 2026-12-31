package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

const wolfTitle = "Wolf apps"

// wolfPage begins a page about Wolf. All of them have the same scene.
func (g gamesScreen) wolfPage(frame gamescene.Frame) catalogPage {
	visit := g.visit
	if visit == nil {
		visit = &gameVisit{}
	}
	subject := &gamepage.Subject{Title: wolfTitle, Console: wolfTitle, Look: gamescene.LookOf(gamescene.Ridge, frame)}
	return catalogPage{title: wolfTitle, game: &gamePage{State: gamepage.State{Subject: subject}, visit: visit}}
}

// wolfWords is a page that tells something about Wolf.
func (g gamesScreen) wolfWords(words gamepage.Words) catalogPage {
	page := g.wolfPage(gamescene.Page)
	if words.Meta == "" {
		words.Meta = wolfTitle
	}
	page.game.Words = &words
	return page
}

// wolfWaits is on screen while Moonlight asks Wolf for its apps.
func (g gamesScreen) wolfWaits() *catalogPage {
	page := g.wolfWords(gamepage.Words{Heading: "Looking for your apps", Text: "Wolf can take up to 40 seconds to answer.", Waits: true})
	return &page
}

// refreshes adds a button that asks for the apps again.
func (g gamesScreen) refreshes(page catalogPage) catalogPage {
	page.put("refresh", gamepage.Item{Icon: gamescene.RefreshIcon, Name: "Refresh", Action: "Refresh"}, nil)
	page.entries[0].reload = true
	page.waiting = g.wolfWaits()
	return page
}

// wolfApps lists what Wolf offers besides the games of the library.
func (g gamesScreen) wolfApps(ctx context.Context) (catalogPage, error) {
	if g.visit == nil {
		g.visit = &gameVisit{}
	}
	apps, err := g.client.Apps(ctx)
	if ctx.Err() != nil {
		return catalogPage{}, ctx.Err()
	}
	if errors.Is(err, games.ErrNotPaired) {
		return g.pairPage(), nil
	}
	if err != nil {
		var told *problem
		if !errors.As(tell(err, appProblems, strangeList), &told) {
			return catalogPage{}, err
		}
		return g.refreshes(g.wolfWords(gamepage.Words{Heading: told.headline, Text: told.text, More: told.more})), nil
	}
	if len(apps) == 0 {
		return g.refreshes(g.wolfWords(gamepage.Words{Heading: "No apps yet", Text: "Wolf has nothing to stream. Add an app there, then refresh."})), nil
	}
	frame := gamescene.Page
	if len(apps) > theme.GameTilesShown {
		frame = gamescene.Grid
	}
	page := g.wolfPage(frame)
	page.game.Apps = true
	for i, app := range apps {
		page.putStart(fmt.Sprint("app:", i, " ", app.Name), gamepage.Item{Name: app.Name, Action: "Start"}, &gameStart{g: g, app: &app})
	}
	return page, nil
}

// pairPage says what comes before Moonlight shows its PIN.
func (g gamesScreen) pairPage() catalogPage {
	page := g.wolfWords(gamepage.Words{Heading: "Pair this TV with Wolf", Text: "You do this once. After that Wolf knows this TV.",
		Steps: []string{"Open Iglo-OS on a phone or computer.", "Go to Gaming, to Pair a device.", "Moonlight shows the PIN here. Type it there."}})
	page.put("pair", gamepage.Item{Icon: gamescene.ArrowIcon, Name: "Show the PIN", Action: "Show the PIN"}, func(ctx context.Context, actions <-chan input.Action) error {
		return tell(withMoonlight(ctx, actions, true, g.client.Pair), pairProblems, pairRefused)
	})
	return page
}
