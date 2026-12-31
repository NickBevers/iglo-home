package app

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// gameMemory keeps where the player was on each console, for as long as the app
// runs. Loaders read it beside the page.
type gameMemory struct {
	mu       sync.Mutex
	consoles map[string]consoleMemory
	counts   map[string]int // games, where the service counts files
}

func (m *gameMemory) count(system string, list []games.Category) {
	if m == nil || len(list) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.counts == nil {
		m.counts = make(map[string]int)
	}
	m.counts[system] = list[0].Count
}

// games is the count on the card of a console. It is the one inside, once that
// is known.
func (m *gameMemory) games(system games.System) int {
	if m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		if count, ok := m.counts[system.ID]; ok {
			return count
		}
	}
	return system.Count
}

type consoleMemory struct {
	category string
	places   map[string]gamehome.Place // by category
}

func (m *gameMemory) recall(system string) consoleMemory {
	if m == nil {
		return consoleMemory{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.consoles[system]
}

func (m *gameMemory) keep(system, category string, place gamehome.Place) {
	if m == nil {
		return
	}
	place.Search, place.Level = false, gamehome.OnGroups
	m.mu.Lock()
	defer m.mu.Unlock()
	// A loader can still read the map that is there.
	places := map[string]gamehome.Place{category: place}
	for id, other := range m.consoles[system].places {
		if id != category {
			places[id] = other
		}
	}
	if m.consoles == nil {
		m.consoles = make(map[string]consoleMemory)
	}
	m.consoles[system] = consoleMemory{category, places}
}

// gameGroups are the categories of one console. The loop owns them.
type gameGroups struct {
	library gameLibrary
	system  string
	list    []games.Category
	at      int
	loaded  map[int]catalogPage // so that a category that was open shows at once
	places  map[int]gamehome.Place
	entered bool
	draw    *surprise // the random game that is on its way
	last    string    // the one before it
}

// browse lists the games of a console by category. An older service has none, so
// it gives the plain list.
func (g gameLibrary) browse(system string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		plain := g.list(system, "", "")
		source, ok := g.catalog.(games.VersionCatalog)
		if !ok {
			return plain(ctx)
		}
		list, err := source.Categories(ctx, system)
		if errors.Is(err, games.ErrNoRoute) {
			return plain(ctx)
		}
		if err != nil {
			page := g.listPage(system)
			page.addRefresh(system, err)
			return page, nil
		}
		g.memory.count(system, list)
		groups := &gameGroups{library: g, system: system, list: list, loaded: map[int]catalogPage{}, places: map[int]gamehome.Place{}}
		memory := g.memory.recall(system)
		for i, category := range list {
			if category.ID == memory.category {
				groups.at = i
			}
			if place, ok := memory.places[category.ID]; ok {
				groups.places[i] = place
			}
		}
		page, err := groups.load()(ctx)
		if errors.Is(err, games.ErrNoRoute) {
			return plain(ctx)
		}
		if err == nil && len(list) == 1 && len(page.gameHome.Rows[gamehome.Games]) == 0 {
			empty := g.listPage(system)
			empty.addNoGames(system)
			return empty, nil
		}
		return groups.show(page, err), nil
	}
}

// load gets the category that has the focus, up to the game that had it before.
func (g *gameGroups) load() catalogLoader {
	place := g.places[g.at]
	return g.library.games(gameList{system: g.system, category: g.list[g.at].ID, until: place.At(gamehome.Games)})
}

// show makes the page of the category from its games, or from what went wrong.
func (g *gameGroups) show(page catalogPage, err error) catalogPage {
	notice := ""
	if err != nil {
		page = g.blank()
		page.gameHome.Loading, page.gameHome.Failed = false, true
		notice = err.Error()
	} else {
		g.loaded[g.at] = page
	}
	page.groups, page.notice = g, notice
	g.dress(page.gameHome)
	return page
}

// renew forgets what the console had before its games changed. The place stays
// with the ID of its category. It is false when that category is gone.
func (g *gameGroups) renew(list []games.Category) (stays bool) {
	places, at := map[int]gamehome.Place{}, 0
	for i, category := range list {
		if old := slices.IndexFunc(g.list, func(c games.Category) bool { return c.ID == category.ID }); old >= 0 {
			if place, ok := g.places[old]; ok {
				places[i] = place
			}
			if old == g.at {
				at, stays = i, true
			}
		}
	}
	for _, page := range g.loaded {
		page.more.end()
	}
	g.list, g.at, g.places, g.loaded = list, at, places, map[int]catalogPage{}
	return stays
}

// blank is a category whose games are on their way.
func (g *gameGroups) blank() catalogPage {
	page := g.library.listPage(g.system)
	page.groups, page.gameHome.Loading = g, true
	g.dress(page.gameHome)
	return page
}

func (g *gameGroups) dress(home *gamehome.State) {
	home.Group, home.Total = g.at, g.list[g.at].Count
	home.Look = gamescene.LookOf(gamescene.PlaceOf(g.system), gamescene.Grid)
	home.Groups = make([]gamehome.Group, len(g.list))
	for i, category := range g.list {
		home.Groups[i] = gamehome.Group{Key: category.ID, Name: category.Label, Detail: groupDetail(category), Total: category.Count}
	}
}

func groupDetail(category games.Category) string {
	count := gameCount(category.Count)
	switch {
	case category.Count == 0:
	case category.ID == "japan":
		return count + " without a version in English"
	case category.ID == "extras":
		return gamehome.Number(category.Count) + " betas, demos and unofficial games"
	case category.ID == "other":
		return count + " of other kinds or without a known kind"
	}
	return count
}

// enter gives the place to begin at. One category needs no names.
func (g *gameGroups) enter(place gamehome.Place) gamehome.Place {
	if g.entered {
		return place
	}
	g.entered = true
	search := place.Search
	place = g.places[g.at]
	place.Search, place.Level = search, gamehome.OnGroups
	if len(g.list) == 1 {
		place.Level = gamehome.InGames
	}
	return place
}

// turnGroup shows another category at once, with its games when they are known.
func (r *catalogRoute) turnGroup(step int) {
	g := r.page.groups
	next := clamp(g.at+step, len(g.list))
	if next == g.at {
		return
	}
	if home := r.page.gameHome; !home.Loading && !home.Failed {
		g.loaded[g.at] = r.page // with the parts that came later
	}
	g.places[g.at] = r.place
	g.at = next
	page, ok := g.loaded[next]
	if !ok {
		page = g.blank()
	}
	place := g.places[next]
	place.Search, place.Level = r.place.Search, gamehome.OnGroups
	r.setGroup(page, place)
}

func (r *catalogRoute) setGroup(page catalogPage, place gamehome.Place) {
	r.page = page
	r.place = page.level(page.gameHome.Follow(place))
	r.focus = page.gameHome.Index(r.place)
	r.rows = rowsOf(page.entries)
}

// level keeps the remote off the names when there is only one.
func (p *catalogPage) level(place gamehome.Place) gamehome.Place {
	if len(p.groups.list) == 1 && place.Level == gamehome.OnGroups && len(p.gameHome.Rows[gamehome.Games]) > 0 {
		place.Level = gamehome.InGames
	}
	return place
}

// wantsGroup says that the games of the category still have to be asked for.
func (r *catalogRoute) wantsGroup() bool {
	return r.page.groups != nil && r.page.gameHome.Loading
}

// foundGroup takes the answer for the category that has the focus.
func (r *catalogRoute) foundGroup(page catalogPage, err error) {
	r.setGroup(r.page.groups.show(page, err), r.place)
}

// retryGroup asks again after an error.
func (r *catalogRoute) retryGroup() {
	r.setGroup(r.page.groups.blank(), r.place)
}

// remember keeps the place for the next visit to this console.
func (r *catalogRoute) remember() {
	if g := r.page.groups; g != nil && !r.page.gameHome.Loading && !r.page.gameHome.Failed {
		g.library.memory.keep(g.system, g.list[g.at].ID, r.place)
	}
}

// surprise is a request for a random game. The page stays as it is meanwhile.
type surprise struct {
	reply chan surpriseResult
	stop  context.CancelFunc
}

type surpriseResult struct {
	game games.Game
	err  error
}

func (g *gameGroups) asking() bool { return g != nil && g.draw != nil }

func (g *gameGroups) surprised() <-chan surpriseResult {
	if !g.asking() {
		return nil
	}
	return g.draw.reply
}

// open gives the page of a random game. It starts nothing.
func (g *gameGroups) open(game games.Game, tiles *gameTiles) error {
	g.last = game.ID
	return g.library.choose(game, games.MainSave, tiles.cover("game:"+game.ID), nil)
}

// surprises says that OK opens a random game.
func (r *catalogRoute) surprises() bool {
	home := r.page.gameHome
	return home.Over(r.place) && r.place.Level == gamehome.OnSurprise && !r.place.Search && home.Surprises()
}

// drop forgets the request, because the player went on.
func (g *gameGroups) drop() {
	if g.asking() {
		g.draw.stop()
		g.draw = nil
	}
}

// ask picks a game of the category. The same one twice is no surprise.
func (g *gameGroups) ask(ctx context.Context) {
	source, category, last := g.library.catalog.(games.VersionCatalog), g.list[g.at].ID, g.last
	ctx, stop := context.WithCancel(ctx)
	g.draw = &surprise{make(chan surpriseResult, 1), stop}
	go func(reply chan<- surpriseResult) {
		var result surpriseResult
		for range theme.GameSurprises {
			result.game, result.err = source.Random(ctx, g.system, category)
			if result.err != nil || result.game.ID != last {
				break
			}
		}
		reply <- result
	}(g.draw.reply)
}

// moveGroups handles the keys above the games.
func (n *catalogNavigation) moveGroups(route *catalogRoute, action input.Action) (handled bool) {
	home := route.page.gameHome
	if route.place.Level == gamehome.OnSurprise {
		switch {
		case action.Kind == input.Back || action.Kind == input.Menu:
			return false
		case action.Repeat:
		case action.Kind == input.Up:
			route.place.Search = true
		case action.Kind == input.Down && len(home.Groups) > 1:
			route.place.Level = gamehome.OnGroups
		case action.Kind == input.Down && len(home.Rows[gamehome.Games]) > 0:
			route.place.Level = gamehome.InGames
		}
		return true
	}
	switch action.Kind {
	case input.Left:
		route.turnGroup(-1)
	case input.Right:
		route.turnGroup(1)
	case input.Up:
		switch {
		case action.Repeat:
		case home.Surprises():
			route.place.Level = gamehome.OnSurprise
		default:
			route.place.Search = true
		}
	case input.Down, input.OK:
		// A held key stays on the names.
		switch {
		case action.Repeat:
		case len(home.Rows[gamehome.Games]) > 0:
			route.place.Level = gamehome.InGames
		case home.Failed && action.Kind == input.OK:
			route.retryGroup()
		}
	default:
		return false
	}
	return true
}

// gameList says which games to ask for.
type gameList struct {
	system, category, query, cursor string
	flat                            bool // one entry for each file, as an older service gives
	have                            int  // so many came before the cursor
	until                           int  // the first part goes on up to this position
}

func (g gameLibrary) fetch(ctx context.Context, l gameList) (games.Page, error) {
	if source, ok := g.catalog.(games.VersionCatalog); ok && !l.flat {
		return source.Grouped(ctx, l.system, l.category, l.query, l.cursor)
	}
	return g.catalog.Games(ctx, l.system, l.query, l.cursor)
}

func (g gameLibrary) listPage(system string) catalogPage {
	return catalogPage{title: g.labels[system], entries: []catalogEntry{g.search(system)},
		gameHome: &gamehome.State{Name: g.labels[system], Names: g.names, Total: g.counts[system]}}
}

func (p *catalogPage) addRefresh(system string, err error) {
	p.add(gamehome.Choices, catalogEntry{row: browser.Row{Title: "Refresh"}, reload: true}, gamehome.Item{Key: "refresh",
		Title: "Refresh", Headline: err.Error(), Action: "Refresh", System: system, Look: gamescene.LookOf(gamescene.PlaceOf(system), gamescene.Page)})
}

// collect gets one part, or as many as the player had seen. When the list has
// changed on the service it starts again, and says so.
func (g gameLibrary) collect(ctx context.Context, l gameList) (results games.Page, restart bool, err error) {
	results, err = g.fetchFilled(ctx, l)
	if l.cursor != "" && errors.Is(err, games.ErrCursor) {
		restart = true
		l.cursor, l.until, l.have = "", l.have, 0
		results, err = g.fetchFilled(ctx, l)
	}
	for err == nil && l.cursor == "" && len(results.Games) <= l.until && l.until > 0 && results.NextCursor != "" {
		next := l
		next.cursor = results.NextCursor
		var part games.Page
		if part, err = g.fetchFilled(ctx, next); err == nil {
			part.Games = append(slices.Clip(results.Games), part.Games...)
			if part.NextCursor == next.cursor {
				part.NextCursor = ""
			}
			results = part
		}
	}
	return results, restart, err
}
