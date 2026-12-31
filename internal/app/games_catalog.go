package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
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
		search: func(query string) catalogLoader { return g.find(system, query) }}
	entry := link("Search", "", func(context.Context) (catalogPage, error) { return page, nil })
	entry.opening = &page
	return entry
}

// find looks in all categories, and in the other names that the service knows.
// An older service finds files by their name.
func (g gameLibrary) find(system, query string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		if _, ok := g.catalog.(games.VersionCatalog); ok {
			page, err := g.games(gameList{system: system, query: query})(ctx)
			if !errors.Is(err, games.ErrNoRoute) {
				return page, err
			}
		}
		return g.list(system, query, "")(ctx)
	}
}

// console opens the list of a console, and shows its name and scene meanwhile.
func (g gameLibrary) console(system games.System) catalogEntry {
	item := gamehome.Item{Key: system.ID, Title: system.Label, Detail: gameCount(g.memory.games(system)),
		System: system.ID, Look: gamescene.LookOf(gamescene.PlaceOf(system.ID), gamescene.Page)}
	entry := link(system.Label, item.Detail, g.browse(system.ID))
	entry.opening = &catalogPage{title: system.Label, gameHome: &gamehome.State{Name: system.Label, Names: g.names}}
	entry.opening.gameHome.Rows[gamehome.Choices] = []gamehome.Item{item}
	return entry
}

func gameCount(count int) string {
	if count == 1 {
		return "1 game"
	}
	return gamehome.Number(count) + " games"
}

func (g gameLibrary) addGames(page *catalogPage, matches []games.Game, row gamehome.Row, remover games.RecentRemover) {
	frame := gamescene.Page
	if row == gamehome.Games {
		frame = gamescene.Grid
	}
	for _, game := range matches {
		title := game.Title
		if row == gamehome.Matches && game.FullTitle != "" && game.Versions == 0 {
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

// list gives one entry for each file.
func (g gameLibrary) list(system, query, cursor string) catalogLoader {
	return g.games(gameList{system: system, query: query, cursor: cursor, flat: true})
}

// fetchFilled skips a few parts without games, because more can follow.
func (g gameLibrary) fetchFilled(ctx context.Context, l gameList) (games.Page, error) {
	results, err := g.fetch(ctx, l)
	for range theme.GameEmptyPages {
		if err != nil || len(results.Games) > 0 || results.NextCursor == "" || results.NextCursor == l.cursor {
			break
		}
		l.cursor = results.NextCursor
		if results, err = g.fetch(ctx, l); results.NextCursor == l.cursor {
			results.NextCursor = ""
		}
	}
	return results, err
}

func (g gameLibrary) games(l gameList) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		page := g.listPage(l.system)
		row, frame := gamehome.Games, gamescene.Grid
		if l.query != "" {
			row, frame = gamehome.Matches, gamescene.Page
			page.gameHome = &gamehome.State{}
		}
		results, restart, err := g.collect(ctx, l)
		switch {
		case err != nil && (!l.flat || l.query != "" || l.cursor != ""):
			return catalogPage{}, err
		case err != nil:
			page.addRefresh(l.system, err)
			return page, nil
		case l.flat && l.query == "" && len(results.Games) == 0 && l.cursor == "" && results.NextCursor == "":
			page.addNoGames(l.system)
			return page, nil
		}
		for i := range results.Games {
			results.Games[i].Save = games.MainSave
		}
		g.addGames(&page, results.Games, row, nil)
		if l.query != "" {
			for i, game := range results.Games {
				note := "Search: " + l.query
				if game.Versions > 1 {
					note = fmt.Sprintf("%d versions", game.Versions)
				}
				page.gameHome.Rows[row][i].Note = note
			}
		}
		if page.restart = restart; restart {
			l.have = 0
			if l.category != "" {
				if page.categories, err = g.catalog.(games.VersionCatalog).Categories(ctx, l.system); err != nil {
					return catalogPage{}, err
				}
				g.memory.count(l.system, page.categories)
			}
		}
		if next := results.NextCursor; next != "" && next != l.cursor {
			page.gameHome.More = true
			rest := l
			rest.cursor, rest.have, rest.until = next, l.have+len(results.Games), 0
			page.more = &gameMore{load: g.games(rest), row: row, title: "More games", waits: len(results.Games) == 0,
				item: gamehome.Item{Key: gamehome.MoreKey, System: l.system, Look: gamescene.LookOf(gamescene.PlaceOf(l.system), frame)}}
			if l.query != "" {
				page.more.title = "More matches"
			}
			if page.more.waits {
				page.showMore(true)
			}
		}
		return page, nil
	}
}

func (p *catalogPage) addNoGames(system string) {
	p.add(gamehome.Choices, catalogEntry{}, gamehome.Item{Key: "empty", Title: "No games yet", Detail: "This console has no games.",
		System: system, Look: gamescene.LookOf(gamescene.PlaceOf(system), gamescene.Page)})
}

// gameMore is the rest of a long list. The list loads it by itself, one part at
// a time, unless waits is set. Then its tile asks for OK.
type gameMore struct {
	load  catalogLoader
	row   gamehome.Row
	title string
	item  gamehome.Item // its tile
	waits bool
	reply <-chan catalogResult // of the request that runs
	stop  context.CancelFunc
}

// ask loads the next part. The request belongs to the list, so it goes on while
// the page of a game covers that.
func (m *gameMore) ask(ctx context.Context) {
	ctx, m.stop = context.WithCancel(ctx)
	reply := make(chan catalogResult, 1)
	m.reply = reply
	go func() { page, err := m.load(ctx); reply <- catalogResult{page, err} }()
}

func (m *gameMore) answer() <-chan catalogResult {
	if m == nil {
		return nil
	}
	return m.reply
}

// end drops the request, if one runs.
func (m *gameMore) end() {
	if m != nil && m.reply != nil {
		m.stop()
		m.reply = nil
	}
}

// showMore puts the tile at the end of the list, or changes its words.
func (p *catalogPage) showMore(waits bool) {
	more, home := p.more, *p.gameHome
	item := more.item
	item.Title, item.Action = "Loading "+strings.ToLower(more.title), ""
	if waits {
		item.Title, item.Action = more.title, "Load more"
	}
	entries, items := p.withoutMore()
	home.Rows[more.row] = append(slices.Clip(items), item)
	p.gameHome = &home
	p.entries = append(slices.Clip(entries), catalogEntry{key: item.Key, row: browser.Row{Title: item.Title}, fresh: true})
}

func (p *catalogPage) withoutMore() ([]catalogEntry, []gamehome.Item) {
	entries, items := p.entries, p.gameHome.Rows[p.more.row]
	if end := len(items) - 1; end >= 0 && items[end].Key == gamehome.MoreKey {
		return entries[:len(entries)-1], items[:end]
	}
	return entries, items
}

// addMore puts the next part in the place of the tile.
func (p *catalogPage) addMore(next catalogPage) {
	entries, items := p.withoutMore()
	home := *p.gameHome
	if next.restart {
		entries, items = entries[:1], nil
	}
	home.More, home.Part = next.gameHome.More, len(items)
	home.Rows[p.more.row] = append(slices.Clip(items), next.gameHome.Rows[p.more.row]...)
	system, empty := p.more.item.System, p.more.row == gamehome.Games && len(home.Rows[p.more.row]) == 0
	p.entries, p.gameHome, p.more, p.notice = append(slices.Clip(entries), next.entries[1:]...), &home, next.more, ""
	if empty {
		p.addNoGames(system)
	}
}

func (r *catalogRoute) showMore(waits bool) {
	before, was := r.page.gameHome, r.place
	r.page.showMore(waits)
	r.place = r.page.gameHome.Hold(r.place, before, was)
	r.rows = rowsOf(r.page.entries)
	r.page.notice = ""
	if r.search != nil {
		r.search.notice = ""
	}
}

// nearEnd says that the list wants its next part.
func (r *catalogRoute) nearEnd() bool {
	return r.page.more != nil && !r.page.more.waits && r.typing() == nil && r.page.gameHome.NearEnd(r.place)
}

// addMore takes the answer for the next part. An error leaves the games alone.
func (r *catalogRoute) addMore(next catalogPage, err error) {
	before, was := r.page.gameHome, r.place
	if err != nil {
		r.page.more.waits = true
		r.showMore(true)
		if r.page.notice = err.Error(); r.search != nil {
			r.page.notice, r.search.notice = "", "Could not load more matches. Choose More to retry."
			if errors.Is(err, games.ErrTVToken) {
				r.search.notice = err.Error()
			}
		}
	} else {
		r.page.addMore(next)
		r.rows = rowsOf(r.page.entries)
		if groups := r.page.groups; groups != nil && next.restart {
			if !groups.renew(next.categories) {
				r.setGroup(groups.blank(), groups.places[groups.at])
				return
			}
			groups.dress(r.page.gameHome)
			r.place = r.page.level(r.place)
		}
	}
	r.place = r.page.gameHome.Hold(r.page.gameHome.Follow(r.place), before, was)
	r.focus = r.page.gameHome.Index(r.place)
	if r.search != nil {
		r.countMatches()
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
	// The page must not wait for that. The next start does.
	defer func() { go g.release(ctx, launch.ID) }()
	return withMoonlight(ctx, actions, false, func(session context.Context) error {
		return g.client.PlayGame(session, games.App{Name: launch.App}, game.Title, artwork)
	})
}

func (g gamesScreen) release(ctx context.Context, launchID string) {
	defer g.turn.leave()
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseLimit)
	defer cancel()
	_ = g.catalog.Cancel(cleanup, launchID)
}

const (
	// prepareLimit is the catalog client's own request timeout.
	prepareLimit = 15 * time.Second
	releaseLimit = 3 * time.Second
)

// gameTurn lets one game follow another. A start holds it from before its
// reservation until that is cancelled, so no two are ever open.
type gameTurn chan struct{}

func (t gameTurn) take(ctx context.Context) error {
	if t == nil {
		return ctx.Err()
	}
	select {
	case t <- struct{}{}:
		// One reading decides, because the cancel can come right after it.
		err := ctx.Err()
		if err != nil {
			t.leave()
		}
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t gameTurn) leave() {
	if t != nil {
		<-t
	}
}

// settle waits for a cancel that still runs when the app ends.
func (t gameTurn) settle() {
	ctx, stop := context.WithTimeout(context.Background(), releaseLimit)
	defer stop()
	_ = t.take(ctx)
}

type prepared struct {
	launch games.Launch
	err    error
}

// prepare reserves the session. The stream has not taken the screen yet, so
// Back still cancels, as Home and Stop do. ready says to go on and stream.
func (g gamesScreen) prepare(ctx context.Context, actions <-chan input.Action, id string, options games.LaunchOptions) (games.Launch, bool, error) {
	done := make(chan prepared, 1)
	waiting, stop := context.WithCancel(ctx)
	defer stop()
	// A cancelled request can still reserve the session, and its ID would be
	// lost. So the request outlives the page, and only the wait for it ends.
	go func() {
		if err := g.turn.take(waiting); err != nil {
			done <- prepared{err: err}
			return
		}
		request, cancel := context.WithTimeout(context.WithoutCancel(ctx), prepareLimit)
		defer cancel()
		launch, err := g.catalog.Prepare(request, id, rand.Text(), options)
		if err != nil {
			g.turn.leave()
		}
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
