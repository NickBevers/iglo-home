package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

type gameLibrary struct {
	gamesScreen
	labels map[string]string
	counts map[string]int
	names  []string // of all consoles, for the size of their titles
}

func (g gameLibrary) search(system string) catalogEntry {
	scope := g.labels[system]
	if scope == "" {
		scope = allConsoles
	}
	page := catalogPage{title: "Search", gameScope: scope, gameHome: &gamehome.State{},
		search: func(query string) catalogLoader { return g.list(system, query, "") }}
	entry := link("Search", "", func(context.Context) (catalogPage, error) { return page, nil })
	entry.opening = &page
	return entry
}

// console opens the list of a console, and shows its name and scene meanwhile.
func (g gameLibrary) console(system games.System) catalogEntry {
	item := gamehome.Item{Key: system.ID, Title: system.Label, Detail: gameCount(system.Count),
		System: system.ID, Look: gamescene.LookOf(gamescene.PlaceOf(system.ID), gamescene.Page)}
	entry := link(system.Label, item.Detail, g.list(system.ID, "", ""))
	entry.opening = &catalogPage{title: system.Label, gameHome: &gamehome.State{Name: system.Label, Names: g.names}}
	entry.opening.gameHome.Rows[gamehome.Choices] = []gamehome.Item{item}
	return entry
}

func gameCount(count int) string {
	if count == 1 {
		return "1 game"
	}
	return fmt.Sprintf("%d games", count)
}

func (g gameLibrary) addGames(page *catalogPage, matches []games.Game, row gamehome.Row, remover games.RecentRemover) {
	frame := gamescene.Page
	if row == gamehome.Games {
		frame = gamescene.Grid
	}
	for _, game := range matches {
		title := game.Title
		if row == gamehome.Matches && game.FullTitle != "" {
			title = game.FullTitle
		}
		detail := g.labels[game.SystemID]
		if detail == "" {
			detail = game.SystemID
		}
		// A held OK must not start a game, also after one has closed.
		entry := catalogEntry{row: browser.Row{Kind: "Game", Title: title, Detail: detail}, keepPage: true, fresh: true}
		var forget func(context.Context) error
		if remover != nil {
			forget = func(ctx context.Context) error { return remover.RemoveRecent(ctx, game.ID, game.Save) }
		}
		entry.play = func(_ context.Context, _ <-chan input.Action, artwork image.Image) error {
			return g.choose(game, game.Save, artwork, forget)
		}
		if game.HasCover {
			entry.artID = "game:" + game.ID
			entry.art = func(ctx context.Context) (io.ReadCloser, error) { return g.catalog.Cover(ctx, game.ID) }
		}
		item := gamehome.Item{Key: game.ID + "/" + string(game.Save), Title: title, Detail: detail, Action: "Open game",
			System: game.SystemID, Art: entry.artID, Look: gamescene.LookOf(gamescene.PlaceOf(game.SystemID), frame)}
		item.Look.Variant = gamescene.Variant(game.ID)
		if game.Save == games.EventSave {
			entry.row.Detail = "Event save"
		}
		page.add(row, entry, item)
	}
}

func (g gameLibrary) list(system, query, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		label := g.labels[system]
		page := catalogPage{title: label, gameHome: &gamehome.State{}, entries: []catalogEntry{g.search(system)}}
		row, frame := gamehome.Matches, gamescene.Page
		if query == "" {
			row, frame = gamehome.Games, gamescene.Grid
			page.gameHome.Name, page.gameHome.Names, page.gameHome.Total = label, g.names, g.counts[system]
		}
		scene := gamescene.LookOf(gamescene.PlaceOf(system), gamescene.Page)
		results, err := g.catalog.Games(ctx, system, query, cursor)
		switch {
		case err != nil && (query != "" || cursor != ""):
			return catalogPage{}, err
		case err != nil:
			page.add(gamehome.Choices, catalogEntry{row: browser.Row{Title: "Refresh"}, reload: true}, gamehome.Item{Key: "refresh",
				Title: "Refresh", Headline: err.Error(), Action: "Refresh", System: system, Look: scene})
			return page, nil
		case query == "" && len(results.Games) == 0 && cursor == "" && results.NextCursor == "":
			page.add(gamehome.Choices, catalogEntry{}, gamehome.Item{Key: "empty",
				Title: "No games yet", Detail: "This console has no games.", System: system, Look: scene})
			return page, nil
		}
		for i := range results.Games {
			results.Games[i].Save = games.MainSave
		}
		g.addGames(&page, results.Games, row, nil)
		if query != "" {
			for i := range page.gameHome.Rows[row] {
				page.gameHome.Rows[row][i].Note = "Search: " + query
			}
		}
		if next := results.NextCursor; next != "" && next != cursor {
			more := link("More", "", g.list(system, query, next))
			more.fresh = true
			more.searchMore = query != ""
			more.appendGrid = query == ""
			title := "More games"
			if more.searchMore {
				title = "More matches"
			}
			look := gamescene.LookOf(gamescene.PlaceOf(system), frame)
			page.add(row, more, gamehome.Item{Key: gamehome.MoreKey, Title: title, Action: "Load more", System: system, Look: look})
		}
		return page, nil
	}
}

func (g gamesScreen) launch(ctx context.Context, actions <-chan input.Action, game games.Game, artwork image.Image, options games.LaunchOptions) error {
	if g.client == nil {
		return errors.New("Set up Moonlight and a Wolf host to play games.")
	}
	launch, ready, err := g.prepare(ctx, actions, game.ID, options)
	if !ready {
		return err
	}
	// The service releases unused requests and leaves claimed sessions alone.
	defer g.release(ctx, launch.ID)
	return withMoonlight(ctx, actions, false, func(session context.Context) error {
		return g.client.PlayGame(session, games.App{Name: launch.App}, game.Title, artwork)
	})
}

func (g gamesScreen) release(ctx context.Context, launchID string) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = g.catalog.Cancel(cleanup, launchID)
}

// prepareLimit is the catalog client's own request timeout.
const prepareLimit = 15 * time.Second

type prepared struct {
	launch games.Launch
	err    error
}

// prepare reserves the session. The stream has not taken the screen yet, so
// Back still cancels, as Home and Stop do. ready says to go on and stream.
func (g gamesScreen) prepare(ctx context.Context, actions <-chan input.Action, id string, options games.LaunchOptions) (games.Launch, bool, error) {
	done := make(chan prepared, 1)
	// A cancelled request can still reserve the session, and its ID would be
	// lost. So the request outlives the page, and only the wait for it ends.
	go func() {
		request, cancel := context.WithTimeout(context.WithoutCancel(ctx), prepareLimit)
		defer cancel()
		launch, err := g.catalog.Prepare(request, id, rand.Text(), options)
		done <- prepared{launch, err}
	}()
	abandon := func(home bool) (games.Launch, bool, error) {
		go func() {
			if reply := <-done; reply.err == nil {
				g.release(ctx, reply.launch.ID)
			}
		}()
		if home {
			return games.Launch{}, false, errReturnHome
		}
		return games.Launch{}, false, nil
	}
	stops := func(action input.Action) bool {
		// The controller mode button does not end a game, also before it starts.
		if action.Kind == input.Home {
			return action.Source != input.ControllerMode
		}
		return action.Kind == input.Back || action.Kind == input.Stop
	}
	for {
		select {
		case <-ctx.Done():
			return abandon(false)
		case action, open := <-actions:
			if !open || stops(action) {
				return abandon(action.Kind == input.Home)
			}
		case reply := <-done:
			// A key pressed before the reply still counts.
			for len(actions) > 0 {
				if action := <-actions; stops(action) {
					done <- reply
					return abandon(action.Kind == input.Home)
				}
			}
			return reply.launch, reply.err == nil, reply.err
		}
	}
}
