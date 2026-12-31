package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

// gamePage is what the TV shows of one game: its cards, a list or a question.
type gamePage struct {
	gamepage.State
	visit *gameVisit
}

// gameVisit is what all pages of one game share, from the moment that it opens.
// Only the loop of the catalogue reads or changes it. Loaders pass it on.
type gameVisit struct {
	gamepage.Subject
	id, system string
	cover      image.Image // what the start of the stream shows
	art        func(context.Context) (io.ReadCloser, error)
	tile       chan *gamehome.Tile // box art that was not there yet
	stage      *gamescene.Stage
}

// choose gives the page of a game the name of its console, which only the
// library knows.
func (g gameLibrary) choose(game games.Game, save games.Save, artwork image.Image, forget func(context.Context) error) error {
	g.gamesScreen.console = g.labels[game.SystemID]
	return g.gamesScreen.choose(game, save, artwork, forget)
}

// visiting begins a visit, unless the page belongs to one.
func (g gamesScreen) visiting(game games.Game, artwork image.Image) gamesScreen {
	if g.visit != nil {
		return g
	}
	name := g.console
	if name == "" {
		name = game.SystemID
	}
	look := gamescene.LookOf(gamescene.PlaceOf(game.SystemID), gamescene.Page)
	look.Variant = gamescene.Variant(game.ID)
	g.visit = &gameVisit{Subject: gamepage.Subject{Title: game.Title, Console: name, Look: look}, id: game.ID, system: game.SystemID, cover: artwork}
	if game.HasCover {
		g.visit.art = func(ctx context.Context) (io.ReadCloser, error) { return g.catalog.Cover(ctx, game.ID) }
	}
	return g
}

// enter takes over the scene and the box art that the page before has. What is
// missing comes later and beside the page.
func (v *gameVisit) enter(ctx context.Context, stage *gamescene.Stage, tiles *gameTiles) {
	if v.stage != nil {
		return
	}
	v.stage = stage
	if tile := tiles.shown["game:"+v.id]; tile != nil {
		v.take(tile)
		return
	}
	system, cover, art := v.system, v.cover, v.art
	if cover != nil {
		v.Look = gamehome.TintOf(system, cover, v.Look)
	} else if art == nil {
		return
	}
	v.tile = make(chan *gamehome.Tile, 1)
	ctx = tiles.visit(ctx)
	go func() {
		var data []byte
		if cover == nil {
			data = readArt(ctx, catalogEntry{art: art})
		}
		tiles.alone(ctx, func() {
			if cover != nil {
				v.tile <- gamehome.CoverTile(system, cover)
			} else if tile, err := gamehome.NewTile(system, bytes.NewReader(data)); err == nil {
				v.tile <- tile
			}
		})
	}()
}

func (v *gameVisit) take(tile *gamehome.Tile) {
	v.Look, v.Art = tile.Tint(v.Look), tile.Front()
	if v.cover == nil {
		v.cover = tile.Cover
	}
}

// late gives box art that was missing when the page opened.
func (p *gamePage) late() <-chan *gamehome.Tile {
	if p == nil {
		return nil
	}
	return p.visit.tile
}

func (p *gamePage) inDialog() bool { return p != nil && p.Dialog != nil }

// cards says that this is the page of the game itself. It takes OK also while
// it loads, because nothing on it needs the answer.
func (p *catalogPage) cards() bool {
	return p.game != nil && p.game.List == "" && p.game.Dialog == nil && len(p.entries) > 0
}

func (o openPage) page() catalogPage {
	page := catalogPage{title: o.title, scene: o.scene}
	if o.show != nil {
		page = *o.show
	}
	page.wait = o.wait
	return page
}

// openGame puts a page on screen that shows before it has loaded.
func (r *catalogRoute) openGame(next openPage) {
	r.page = next.page()
	if r.page.game != nil && r.page.reloadOnReturn {
		r.rows = rowsOf(r.page.entries) // the answer then keeps the focus
	}
}

func (g gamesScreen) page(save games.Save) *gamePage {
	return &gamePage{State: gamepage.State{Subject: &g.visit.Subject, EventSave: save == games.EventSave}, visit: g.visit}
}

func (p *catalogPage) put(key string, item gamepage.Item, run catalogAction) {
	entry := command(item.Name, run)
	entry.key, entry.row.Detail, entry.fresh = key, item.Detail, true
	p.entries = append(p.entries, entry)
	p.game.Items = append(p.game.Items, item)
}

// putStart is for what plays a game.
func (p *catalogPage) putStart(key string, item gamepage.Item, run catalogAction) {
	p.put(key, item, run)
	p.entries[len(p.entries)-1].starts = true
}

// opening keeps the page on screen while the one behind a card loads.
func (p *gamePage) opening(title string, card int) *catalogPage {
	state := p.State
	state.At, state.Detail = card, "Loading "+strings.ToLower(title)
	return &catalogPage{title: title, game: &gamePage{State: state, visit: p.visit}}
}

// failed is the page of a load that gave an error.
func (p *gamePage) failed(title string, err error) catalogPage {
	page := catalogPage{title: title, notice: err.Error(), retry: true,
		game: &gamePage{State: gamepage.State{Subject: p.Subject, EventSave: p.EventSave, List: title}, visit: p.visit}}
	page.put("retry", gamepage.Item{Icon: gamescene.RefreshIcon, Name: "Retry", Action: "Retry"}, nil)
	page.entries[0].reload = true
	return page
}

// choose shows the page of a game at once and looks up what more there is for
// this save. A game from Recently played has forget.
func (g gamesScreen) choose(game games.Game, save games.Save, artwork image.Image, forget func(context.Context) error) error {
	g = g.visiting(game, artwork)
	var shown atomic.Pointer[gameExtras]
	show := g.startPage(game, save, artwork, gameExtras{looking: true}, forget)
	show.game.Detail = "Looking for checkpoints"
	if save == games.MainSave && game.SystemID != "gc" {
		show.game.Detail += " and events"
	} else if save == games.MainSave {
		show.game.Detail = "Looking for events"
	}
	return openPage{title: game.Title, wait: waitBack, show: &show, loader: func(ctx context.Context) (catalogPage, error) {
		var before gameExtras
		if last := shown.Load(); last != nil {
			before = *last
		}
		found := g.extras(ctx, game, save, before)
		page := g.startPage(game, save, artwork, found, forget)
		shown.Store(&found)
		return page, nil
	}}
}

// start gives the action that plays one save. The save and its checkpoints were
// fetched together, so they also travel together in every launch.
func (g gamesScreen) start(game games.Game, save games.Save, checkpoint string) catalogAction {
	return func(ctx context.Context, actions <-chan input.Action) error {
		// The server resumes a checkpoint only with autosave on.
		options := games.LaunchOptions{AutoSave: g.autoSave(game) || checkpoint != "", CheckpointID: checkpoint, Save: save}
		return g.launch(ctx, actions, game, g.visit.cover, options)
	}
}

// startPage has a card for each thing to do with one save. Events, restores and
// new event saves change what it holds, so it loads again on the way back.
func (g gamesScreen) startPage(game games.Game, save games.Save, artwork image.Image, found gameExtras, forget func(context.Context) error) catalogPage {
	g = g.visiting(game, artwork)
	page := catalogPage{title: game.Title, reloadOnReturn: true, game: g.page(save)}
	page.game.Detail = "Choose where to start"
	if found.missed {
		page.notice = "Some choices did not load. Press Back and open the game again."
	}
	from := "From your in-game save"
	if save == games.EventSave {
		from = "From the event save"
	}
	page.putStart("save", gamepage.Item{Icon: gamescene.StartIcon, Name: "Start", Detail: from, Action: "Start"}, g.start(game, save, ""))
	open := func(key string, icon gamescene.Icon, name, detail string, run catalogAction) {
		page.put(key, gamepage.Item{Icon: icon, Name: name, Detail: detail, Action: "Open"}, run)
	}
	if points := found.checkpoints; len(points) > 0 {
		latest := points[0].Created
		for _, point := range points {
			if point.Created.After(latest) {
				latest = point.Created
			}
		}
		when := g.when(latest)
		open("checkpoints", gamescene.CheckpointsIcon, "Checkpoints", "Latest "+strings.ToLower(when[:1])+when[1:], func(context.Context, <-chan input.Action) error {
			show := g.pointsPage(game, save, points)
			show.game.Detail = "Loading checkpoints"
			return openPage{title: show.title, show: &show, loader: g.points(game, save)}
		})
	}
	if found.eventSave {
		open("event-save", gamescene.EventSaveIcon, "Event save", "The copy that gets the gifts", func(context.Context, <-chan input.Action) error {
			return g.choose(game, games.EventSave, artwork, nil)
		})
	}
	if count := len(found.events); count > 0 {
		card := len(page.entries)
		open("events", gamescene.EventsIcon, "Events", fmt.Sprintf("%d to choose from", count), func(context.Context, <-chan input.Action) error {
			return openPage{title: "Events", show: page.game.opening("Events", card), loader: g.events(game, artwork)}
		})
	}
	if count := len(found.backups); count > 0 {
		detail := fmt.Sprintf("%d copies of your event save", count)
		if count == 1 {
			detail = "1 copy of your event save"
		}
		open("backups", gamescene.BackupsIcon, "Save backups", detail, func(context.Context, <-chan input.Action) error {
			show := g.backupsPage(game, found.backups)
			show.game.Detail = "Loading save backups"
			return openPage{title: show.title, show: &show, loader: g.backups(game)}
		})
	}
	if forget != nil && !found.looking {
		card := len(page.entries)
		open("remove", gamescene.RemoveIcon, "Remove", "From Recently played", func(context.Context, <-chan input.Action) error {
			return g.ask(page.game.removal(card, "", forget))
		})
	}
	if len(page.entries) == 1 {
		page.game.Detail = "Ready to play"
	}
	return page
}

// points lists the checkpoints of one save. The rows from before a game are too
// old to resume, so they take no OK until the answer is there.
func (g gamesScreen) points(game games.Game, save games.Save) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		list, err := g.catalog.Checkpoints(ctx, game.ID, save)
		if err != nil {
			return catalogPage{}, err
		}
		return g.pointsPage(game, save, usable(list)), nil
	}
}

func (g gamesScreen) pointsPage(game games.Game, save games.Save, points []games.Checkpoint) catalogPage {
	page := catalogPage{title: "Checkpoints", reloadOnReturn: true, game: g.page(save)}
	page.game.List, page.game.Detail = page.title, "Choose where to continue"
	if save == games.EventSave {
		page.game.Detail = "Event save. Choose where to continue"
	}
	if len(points) == 0 {
		page.game.Detail = "No checkpoints yet."
	}
	for _, point := range points {
		key, item := "point:"+point.ID, gamepage.Item{Icon: gamescene.CheckpointsIcon, Name: point.Name, Detail: g.when(point.Created), Action: "Continue"}
		if point.Kind == "auto" {
			key, item.Icon, item.Name = "latest", gamescene.StartIcon, "Latest checkpoint"
		} else if item.Name == "" {
			item.Name = "Checkpoint"
		}
		page.putStart(key, item, g.start(game, save, point.ID))
	}
	return page
}

func (g gamesScreen) backups(game games.Game) catalogLoader {
	g = g.visiting(game, nil)
	return func(ctx context.Context) (catalogPage, error) {
		list, err := g.catalog.SaveBackups(ctx, game.ID)
		if err != nil {
			return catalogPage{}, err
		}
		return g.backupsPage(game, list), nil
	}
}

func (g gamesScreen) backupsPage(game games.Game, backups []games.SaveBackup) catalogPage {
	// A restore adds a backup, so the list loads again on the way back.
	page := catalogPage{title: "Save backups", reloadOnReturn: true, game: g.page(games.MainSave)}
	page.game.List, page.game.Detail = page.title, "Choose an event save to restore"
	if len(backups) == 0 {
		page.game.Detail = "No save backups yet."
	}
	for i, backup := range backups {
		reason := "Before an event"
		if backup.Reason == "restore" {
			reason = "Before a restore"
		}
		when := g.when(backup.Created)
		page.put(backup.ID, gamepage.Item{Icon: gamescene.BackupsIcon, Name: when, Detail: reason, Action: "Restore"}, func(context.Context, <-chan input.Action) error {
			return g.ask(page.game.restore(i, when, reason, func(ctx context.Context) error {
				return g.catalog.RestoreBackup(ctx, game.ID, backup.ID)
			}))
		})
	}
	return page
}

// ask puts a question over the page at once.
func (g gamesScreen) ask(page catalogPage) error {
	return openPage{title: page.title, show: &page, ready: true, loader: func(context.Context) (catalogPage, error) { return page, nil }}
}

// question is a dialog over an item. It ignores an OK from before it was on
// screen, and its buttons take no held one.
func (p *gamePage) question(item int, ask gamepage.Dialog, buttons ...catalogEntry) catalogPage {
	state := p.State
	for i := range buttons {
		buttons[i].fresh = true
		ask.Buttons = append(ask.Buttons, buttons[i].row.Title)
	}
	state.Dialog, state.At = &ask, item
	return catalogPage{title: ask.Meta, confirms: true, game: &gamePage{State: state, visit: p.visit}, entries: buttons}
}

// sending stands in for the question until the change has ended. The question
// is gone, so nobody can send the change twice from it.
func (p *gamePage) sending(item int, meta, heading, text string, sent catalogLoader) error {
	page := p.question(item, gamepage.Dialog{Meta: meta, Heading: heading, Text: text})
	return openPage{title: meta, replace: true, wait: waitHold, show: &page, loader: sent}
}

// restore asks before a backup replaces the event save. Cancel comes first.
func (p *gamePage) restore(item int, when, reason string, change func(context.Context) error) catalogPage {
	const main, same = "Your main save", "Stays as it is"
	return p.question(item, gamepage.Dialog{Meta: when, Heading: "Restore the event save?",
		Text: reason + ". The present event save is backed up first.", Fact: main, Value: same},
		command("Cancel", closePage), command("Restore", func(ctx context.Context, _ <-chan input.Action) error {
			return p.sending(item, when, "Restoring the event save", "Your main save stays as it is.", sendChange(ctx, func(ctx context.Context) catalogPage {
				note := gamepage.Dialog{Meta: when, Heading: "Event save restored", Text: "Start Event save to use it.", Fact: main, Value: same}
				if err := change(ctx); err != nil {
					note.Heading, note.Text = "The event save was not restored", err.Error()
				}
				return p.question(item, note, command("Done", closePage))
			}))
		}))
}

// removal asks before an entry leaves Recently played. Cancel comes first.
// After removal it closes itself and the page of the game, so the list loads
// again.
func (p *gamePage) removal(item int, problem string, remove func(context.Context) error) catalogPage {
	stay := "Your saves and checkpoints stay."
	if p.EventSave {
		stay = "Your event save and checkpoints stay."
	}
	return p.question(item, gamepage.Dialog{Meta: p.Title, Heading: "Remove from Recently played?", Text: stay, Error: problem},
		command("Cancel", closePage), command("Remove", func(ctx context.Context, _ <-chan input.Action) error {
			return p.sending(item, p.Title, "Removing from Recently played", stay, sendChange(ctx, func(ctx context.Context) catalogPage {
				if err := remove(ctx); err != nil {
					return p.removal(item, err.Error(), remove)
				}
				return catalogPage{closes: 2}
			}))
		}))
}

// shownGame names what is on screen and has the focus. An OK from before that
// came on screen was meant for something else.
type shownGame struct {
	page  *gamePage // only for a list, whose rows can change with each load
	visit *gameVisit
	save  bool
	key   string
}

func (r *catalogRoute) shownGame() (shown shownGame) {
	page := r.page.game
	if page == nil {
		return shown
	}
	shown = shownGame{visit: page.visit, save: page.EventSave}
	if !r.page.cards() {
		shown.page = page
	}
	if r.focus < len(r.page.entries) {
		shown.key = r.page.entries[r.focus].key
	}
	return shown
}

// gameWatch knows since when the TV shows what a key would act on.
type gameWatch struct {
	page             *gamePage
	entries          []catalogEntry
	card             shownGame
	layoutAt, cardAt time.Time
}

// show takes note of a page of a game that has just come on screen.
func (w *gameWatch) show(r *catalogRoute, at time.Time) {
	page, was := r.page.game, w.page
	if was == nil || page.visit != was.visit || page.EventSave != was.EventSave || page.List != was.List || page.Dialog != was.Dialog ||
		!slices.EqualFunc(r.page.entries, w.entries, func(a, b catalogEntry) bool { return a.key == b.key }) {
		w.layoutAt = at
	}
	if card := r.shownGame(); card != w.card {
		w.card, w.cardAt = card, at
	}
	w.page, w.entries = page, r.page.entries
}

// early says that a key was pressed before the page, its cards or its question
// were on screen. Only OK on a card that was there already stays good, and not
// after an arrow that came too early. A question takes no held arrow either.
func (w *gameWatch) early(r *catalogRoute, action input.Action, pressed time.Time, header headerControl) bool {
	switch action.Kind {
	case input.Up, input.Down, input.Left, input.Right:
		if pressed.Before(w.layoutAt) {
			w.cardAt = w.layoutAt
			return true
		}
		return action.Repeat && r.page.game.inDialog()
	case input.OK:
		return header == headerNone && pressed.Before(w.cardAt)
	}
	return false
}

func (r *catalogRoute) gameView() gamepage.View {
	page := r.page.game
	view := gamepage.View{State: &page.State, Focus: r.focus, First: r.top, Notice: r.page.notice, Opening: len(r.page.entries) == 0}
	if r.failed != "" && !r.page.retry {
		view.Notice = r.failed
	}
	view.Reveal()
	r.top = view.First
	return view
}

// movePage handles the arrows on the page of a game. Back always leaves it.
func (n *catalogNavigation) movePage(route *catalogRoute, action input.Action, header headerControl, hasSettings bool) (next headerControl, handled bool) {
	arrow := action.Kind == input.Up || action.Kind == input.Down || action.Kind == input.Left || action.Kind == input.Right
	if !arrow {
		if action.Kind == input.Back {
			header = headerNone
		}
		return header, false
	}
	if len(route.page.entries) == 0 && len(route.page.game.Items) > 0 {
		return header, true // another page is about to open
	}
	if header != headerNone {
		if hasSettings && header == headerSettings && action.Kind == input.Left {
			return header, true
		}
		return header.move(action, hasSettings, false), true
	}
	at, stays := route.page.game.Move(route.focus, action.Kind)
	if !stays {
		return header.move(action, hasSettings, true), true
	}
	if route.page.game.List == "" || route.page.game.Dialog != nil {
		route.focus = at
		return header, true
	}
	if action.Kind == input.Up || action.Kind == input.Down {
		n.move(route, n.pace(action), func(at int) int {
			next, _ := route.page.game.Move(at, action.Kind)
			return next
		}, 0, len(route.page.entries))
	}
	return header, true
}
