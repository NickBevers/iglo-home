package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// consoles is the start page: the games played last, with the consoles under
// them. Its entries are Search, the games and the consoles, in that order.
func (g gamesScreen) consoles(ctx context.Context) (catalogPage, error) {
	library := gameLibrary{g, make(map[string]string)}
	played := make(chan recentGames, 1)
	history, hasHistory := g.catalog.(games.RecentCatalog)
	patience := time.NewTimer(theme.GameHistoryWait)
	defer patience.Stop()
	if hasHistory {
		// It goes on after this load, until the page closes or loads again.
		go func() {
			// A removal or gift can outlive its visit. Its time limit bounds this.
			err := settled(ctx)
			var list []games.Game
			if err == nil {
				list, err = history.Recent(ctx)
			}
			played <- recentGames{list, err}
		}()
	}

	systems, err := g.catalog.Systems(ctx)
	if err != nil || len(systems) == 0 {
		headline := "No consoles yet"
		if err != nil {
			headline = err.Error()
		}
		page := library.home()
		page.add(gamehome.Choices, catalogEntry{row: browser.Row{Title: "Refresh"}, reload: true}, gamehome.Item{Key: "refresh",
			Title: "Refresh", Detail: "Look for games again", Headline: headline, Action: "Refresh", Look: gamescene.LookOf(gamescene.Igloo, gamescene.Page)})
		library.addApps(&page, gamehome.Choices)
		return page, nil
	}
	for _, system := range systems {
		library.labels[system.ID] = system.Label
	}
	if !hasHistory {
		return library.start(systems, nil, recentGames{}), nil
	}
	select {
	case answer := <-played:
		return library.start(systems, history, answer), ctx.Err()
	case <-ctx.Done():
		return catalogPage{}, ctx.Err()
	case <-patience.C:
		// The consoles can take longer than the history did.
		select {
		case answer := <-played:
			return library.start(systems, history, answer), ctx.Err()
		default:
		}
	}
	page := library.start(systems, nil, recentGames{})
	page.gameHome.Partial = true
	for i := range systems {
		page.gameHome.Rows[gamehome.Consoles][i].Note = "Recently played is loading."
	}
	later := make(chan catalogPage, 1)
	page.later = later
	go func() { later <- library.start(systems, history, <-played) }()
	return page, nil
}

type recentGames struct {
	games []games.Game
	err   error
}

func (g gameLibrary) home() catalogPage {
	return catalogPage{title: "Games", gameHome: &gamehome.State{}, reloadOnReturn: true, entries: []catalogEntry{g.search("")}, initialFocus: 1}
}

func (p *catalogPage) add(row gamehome.Row, entry catalogEntry, item gamehome.Item) {
	entry.key = item.Key
	p.entries = append(p.entries, entry)
	p.gameHome.Rows[row] = append(p.gameHome.Rows[row], item)
}

func (g gameLibrary) addApps(page *catalogPage, row gamehome.Row) {
	if g.client.HasWolfApps() {
		page.add(row, link("Wolf apps", "", g.root), gamehome.Item{Key: "wolf", Title: "Wolf apps", Detail: "Other apps to stream",
			Action: "Show apps", Look: gamescene.LookOf(gamescene.Igloo, gamescene.Page)})
	}
}

// start is the page with the consoles. A service without history has none.
func (g gameLibrary) start(systems []games.System, history games.RecentCatalog, played recentGames) catalogPage {
	page, note := g.home(), ""
	if history != nil {
		page.gameHome.Partial = played.err != nil
		if played.err != nil && !errors.Is(played.err, games.ErrRecentUnavailable) {
			note = played.err.Error()
		}
		g.addRecent(&page, history, played.games)
		if played.err == nil && len(page.gameHome.Rows[gamehome.Recent]) == 0 {
			note = "Games that you play will show here first."
		}
	}
	for _, system := range systems {
		detail := fmt.Sprintf("%d games", system.Count)
		if system.Count == 1 {
			detail = "1 game"
		}
		page.add(gamehome.Consoles, link(system.Label, detail, g.list(system.ID, "", "")), gamehome.Item{Key: system.ID, Title: system.Label,
			Detail: detail, Note: note, Action: "Browse games", System: system.ID, Look: gamescene.LookOf(gamescene.PlaceOf(system.ID), gamescene.Page)})
	}
	g.addApps(&page, gamehome.Consoles)
	return page
}

func (g gameLibrary) addRecent(page *catalogPage, history games.RecentCatalog, played []games.Game) {
	// A game can show twice, once for each of its saves.
	seen := make(map[[2]string]bool)
	available := make([]games.Game, 0, len(played))
	for _, game := range played {
		key := [2]string{game.ID, string(game.Save)}
		if !seen[key] && g.labels[game.SystemID] != "" {
			available = append(available, game)
			seen[key] = true
		}
	}
	remover, _ := history.(games.RecentRemover)
	first := len(page.entries)
	g.addGames(page, available, theme.GameCoverSize, remover)
	for i, game := range available {
		entry := page.entries[first+i]
		item := gamehome.Item{Key: entry.key, Title: game.Title, Detail: g.labels[game.SystemID], Note: "Main save", Action: "Choose where to start",
			System: game.SystemID, Art: entry.artID, Look: gamescene.LookOf(gamescene.PlaceOf(game.SystemID), gamescene.Page)}
		item.Look.Variant = gamescene.Variant(game.ID)
		if game.Save == games.EventSave {
			item.Note, item.Save, item.EventSave = "Event save. Your main save stays as it is.", "Event save", true
		} else if seen[[2]string{game.ID, string(games.EventSave)}] {
			item.Save = "Main save"
		}
		page.gameHome.Rows[gamehome.Recent] = append(page.gameHome.Rows[gamehome.Recent], item)
	}
}

// gameTiles gets the box art of the recent games, one at a time and beside the
// page, from the selection outward. The catalogue loop owns it.
type gameTiles struct {
	shown  map[string]*gamehome.Tile
	failed map[string]bool // until the page loads again
	ready  chan tileResult
	job    int                // the running one, or 0
	jobs   int                // begun so far
	stop   context.CancelFunc // ends the running job
}

type tileResult struct {
	job  int
	art  string
	tile *gamehome.Tile
}

func newGameTiles() *gameTiles {
	return &gameTiles{shown: map[string]*gamehome.Tile{}, failed: map[string]bool{}, ready: make(chan tileResult, 1), stop: func() {}}
}

// renew begins a page that has just loaded. What was asked for the page before
// says nothing about this one.
func (t *gameTiles) renew() {
	t.stop()
	t.job = 0
	clear(t.failed)
}

// near gives the recent entries that keep their art, with the closest first,
// until yield returns false.
func (t *gameTiles) near(route *catalogRoute, yield func(entry *catalogEntry, item *gamehome.Item) bool) {
	items := route.page.gameHome.Rows[gamehome.Recent]
	at := route.place.At(gamehome.Recent)
	for away := range theme.GameTiles / 2 {
		for _, i := range [...]int{at + away, at - away} {
			if i >= 0 && i < len(items) && (away > 0 || i == at) && !yield(&route.page.entries[1+i], &items[i]) {
				return
			}
		}
	}
}

// next starts on the closest art that is missing.
func (t *gameTiles) next(ctx context.Context, route *catalogRoute) {
	if t.job != 0 || route.page.gameHome == nil {
		return
	}
	t.near(route, func(entry *catalogEntry, item *gamehome.Item) bool {
		if entry.art == nil || t.shown[item.Art] != nil || t.failed[item.Art] {
			return true
		}
		t.jobs++
		t.job = t.jobs
		ctx, t.stop = context.WithCancel(ctx)
		number, job, system := t.job, *entry, item.System
		go func() {
			tile, err := gamehome.NewTile(system, bytes.NewReader(readArt(ctx, job)))
			if err != nil {
				tile = nil
			}
			select {
			case t.ready <- tileResult{number, job.artID, tile}:
			case <-ctx.Done():
			}
		}()
		return false
	})
}

func (t *gameTiles) receive(result tileResult, route *catalogRoute) bool {
	if result.job != t.job {
		return false
	}
	t.stop()
	t.job = 0
	if result.tile == nil {
		t.failed[result.art] = true
		return false
	}
	if len(t.shown) >= theme.GameTiles {
		keep := map[string]bool{}
		if route.page.gameHome != nil {
			t.near(route, func(_ *catalogEntry, item *gamehome.Item) bool { keep[item.Art] = true; return true })
		}
		for art := range t.shown {
			if !keep[art] {
				delete(t.shown, art)
			}
		}
	}
	t.shown[result.art] = result.tile
	return true
}

func (t *gameTiles) cover(art string) image.Image {
	if tile := t.shown[art]; tile != nil {
		return tile.Cover
	}
	return nil
}

// moveHome handles the arrows on the start page, and Back in its header.
func (n *catalogNavigation) moveHome(route *catalogRoute, action input.Action, header headerControl, hasSettings bool) (next headerControl, handled bool) {
	state, place := route.page.gameHome, &route.place
	defer func() { route.focus = state.Index(*place) }()
	if header != headerNone {
		next = header.move(action, hasSettings, false)
		if next != header {
			place.Search = action.Kind == input.Left
		}
		return next, headerDirection(action.Kind)
	}
	arrow := action.Kind == input.Up || action.Kind == input.Down || action.Kind == input.Left || action.Kind == input.Right
	if place.Search {
		switch action.Kind {
		case input.Right:
			return header.move(action, hasSettings, true), true
		case input.Down, input.Back:
			place.Search = false
			return header, true
		}
		return header, arrow
	}
	if !arrow {
		return header, false
	}
	action = n.pace(action)
	switch action.Kind {
	case input.Up, input.Down:
		// A held key stays in its row.
		if action.Repeat {
			break
		}
		down := action.Kind == input.Down
		moved, ok := state.Switch(*place, down)
		if *place = moved; !ok && !down {
			place.Search = true
		}
	default:
		step := 1
		if action.Kind == input.Left {
			step = -1
		}
		first, end := state.Range(*place)
		n.move(route, action, func(focus int) int { return min(end-1, max(first, focus+step)) }, first, end)
		*place = state.Select(*place, route.focus)
	}
	return header, true
}
