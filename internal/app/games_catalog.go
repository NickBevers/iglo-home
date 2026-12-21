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
	if g.client != nil {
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

func (g gameLibrary) list(system, query, cursor string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		results, err := g.catalog.Games(ctx, system, query, cursor)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: g.labels[system]}
		size := theme.GameCoverSize
		if query == "" {
			page.gallery = &filmgallery.Layout{HeaderSearch: true, Navigation: 1, Active: -1, Cards: filmgallery.Squares}
			page.entries = []catalogEntry{g.search(system)}
			page.initialFocus = 1
			if len(results.Games) == 0 && cursor == "" && results.NextCursor == "" {
				page.gallery.Empty = &filmempty.State{Heading: page.title, Title: "No games yet"}
			}
		} else {
			page.gameScope = "Games"
			size = theme.SearchSquareArt
		}
		for _, game := range results.Games {
			entry := command(game.Title, func(ctx context.Context, actions <-chan input.Action) error {
				return g.launch(ctx, actions, game.ID)
			})
			entry.keepPage = true
			entry.row.Kind = "Game"
			entry.row.Detail = g.labels[game.SystemID]
			if entry.row.Detail == "" {
				entry.row.Detail = game.SystemID
			}
			if game.HasCover {
				entry.artID = "game:" + game.ID
				entry.artPreview = image.Pt(size, size)
				entry.artContain = true
				entry.art = func(ctx context.Context) (io.ReadCloser, error) { return g.catalog.Cover(ctx, game.ID) }
			}
			page.entries = append(page.entries, entry)
		}
		if next := results.NextCursor; next != "" && next != cursor {
			more := link("More", "", g.list(system, query, next))
			more.searchMore = query != ""
			more.appendGrid = query == ""
			page.entries = append(page.entries, more)
		}
		return page, nil
	}
}

func (g gamesScreen) launch(ctx context.Context, actions <-chan input.Action, id string) error {
	if g.client == nil {
		return errors.New("Set up Moonlight and a Wolf host to play games.")
	}
	return withMoonlight(ctx, actions, false, func(session context.Context) error {
		launch, err := g.catalog.Prepare(session, id, rand.Text())
		if err != nil {
			return err
		}
		// The service releases unused requests and leaves claimed sessions alone.
		defer func() {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			_ = g.catalog.Cancel(cleanup, launch.ID)
		}()
		if err := session.Err(); err != nil {
			return err
		}
		return g.client.Play(session, games.App{Name: launch.App})
	})
}
