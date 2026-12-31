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
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/filmempty"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
)

type gameLibrary struct {
	gamesScreen
	labels map[string]string
}

func (g gamesScreen) consoles(ctx context.Context) (catalogPage, error) {
	systems, err := g.catalog.Systems(ctx)
	library := gameLibrary{g, make(map[string]string)}
	page := catalogPage{title: "Games", gallery: &filmgallery.Layout{HeaderSearch: true, Cards: filmgallery.Consoles, Active: -1}}
	if g.client.HasWolfApps() {
		page.entries = append(page.entries, link("Wolf apps", "", g.root))
	}
	page.entries = append(page.entries, library.search(""))
	page.notice = "Choose a console"
	page.gallery.Navigation = len(page.entries)
	page.initialFocus = page.gallery.Navigation
	if err != nil || len(systems) == 0 {
		page.notice = "No consoles yet"
		if err != nil {
			page.notice = err.Error()
		}
		page.entries = append(page.entries, catalogEntry{row: browser.Row{Title: "Refresh"}, reload: true})
		return page, nil
	}
	if history, ok := g.catalog.(games.RecentCatalog); ok {
		entry := link("Recently played", "", library.recent(history))
		entry.row.Kind = browser.RecentGames
		page.entries = append(page.entries, entry)
	}
	for _, system := range systems {
		library.labels[system.ID] = system.Label
		detail := fmt.Sprintf("%d games", system.Count)
		if system.Count == 1 {
			detail = "1 game"
		}
		entry := link(system.Label, detail, library.list(system.ID, "", ""))
		entry.row.ConsoleID = system.ID
		page.entries = append(page.entries, entry)
	}
	return page, nil
}

func (g gameLibrary) search(system string) catalogEntry {
	return link("Search", "", func(context.Context) (catalogPage, error) {
		scope := g.labels[system]
		if scope == "" {
			scope = "All consoles"
		}
		return catalogPage{title: "Search", gameScope: scope, search: func(query string) catalogLoader { return g.list(system, query, "") }}, nil
	})
}

func (g gameLibrary) grid(title, system string) catalogPage {
	return catalogPage{
		title: title, entries: []catalogEntry{g.search(system)}, initialFocus: 1,
		gallery: &filmgallery.Layout{HeaderSearch: true, Navigation: 1, Active: -1, Cards: filmgallery.Squares},
	}
}

func (g gameLibrary) recent(history games.RecentCatalog) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		page := g.grid("Recently played", "")
		// A launch or a gift changes this list, also one made through Search.
		page.reloadOnReturn = true
		// A removal or gift can outlive its visit. Its time limit bounds this.
		if err := settled(ctx); err != nil {
			return page, err
		}
		matches, err := history.Recent(ctx)
		if err != nil {
			if errors.Is(err, games.ErrRecentUnavailable) {
				page.gallery.Empty = &filmempty.State{Heading: page.title, Title: err.Error()}
				return page, nil
			}
			return catalogPage{}, err
		}
		// A game can show twice, once for each of its saves.
		seen := make(map[[2]string]bool)
		available := make([]games.Game, 0, len(matches))
		for _, game := range matches {
			key := [2]string{game.ID, string(game.Save)}
			if !seen[key] && g.labels[game.SystemID] != "" {
				available = append(available, game)
				seen[key] = true
			}
		}
		if len(available) == 0 {
			page.gallery.Empty = &filmempty.State{Heading: page.title, Title: "No games played yet", Body: "Play a game from the console picker to see it here."}
		}
		remover, _ := history.(games.RecentRemover)
		g.addGames(&page, available, theme.GameCoverSize, remover)
		return page, nil
	}
}

func (g gameLibrary) addGames(page *catalogPage, matches []games.Game, size int, remover games.RecentRemover) {
	for _, game := range matches {
		title := game.Title
		if page.gameScope != "" && game.FullTitle != "" {
			title = game.FullTitle
		}
		// A held OK must not start a game, also after one has closed.
		entry := catalogEntry{row: browser.Row{Kind: "Game", Title: title}, keepPage: true, fresh: true, thumbArt: true}
		entry.key = game.ID + "/" + string(game.Save)
		var forget func(context.Context) error
		if remover != nil {
			forget = func(ctx context.Context) error { return remover.RemoveRecent(ctx, game.ID, game.Save) }
		}
		entry.play = func(_ context.Context, _ <-chan input.Action, artwork image.Image) error {
			return g.choose(game, game.Save, artwork, forget)
		}
		entry.row.Detail = g.labels[game.SystemID]
		if entry.row.Detail == "" {
			entry.row.Detail = game.SystemID
		}
		if game.Save == games.EventSave {
			entry.row.Detail = "Event save"
		}
		if game.HasCover {
			entry.artID = "game:" + game.ID
			entry.artPreview = image.Pt(size, size)
			entry.artContain = true
			entry.art = func(ctx context.Context) (io.ReadCloser, error) { return g.catalog.Cover(ctx, game.ID) }
		}
		page.entries = append(page.entries, entry)
	}
}

func (g gameLibrary) list(system, query, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		results, err := g.catalog.Games(ctx, system, query, cursor)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: g.labels[system]}
		size := theme.GameCoverSize
		if query == "" {
			page = g.grid(page.title, system)
			if len(results.Games) == 0 && cursor == "" && results.NextCursor == "" {
				page.gallery.Empty = &filmempty.State{Heading: page.title, Title: "No games yet"}
			}
		} else {
			page.gameScope = "Games"
			size = theme.SearchSquareArt
		}
		for i := range results.Games {
			results.Games[i].Save = games.MainSave
		}
		g.addGames(&page, results.Games, size, nil)
		if next := results.NextCursor; next != "" && next != cursor {
			more := link("More", "", g.list(system, query, next))
			more.searchMore = query != ""
			more.appendGrid = query == ""
			page.entries = append(page.entries, more)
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
