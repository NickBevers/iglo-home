package app

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
)

// gameExtrasLimit is how long OK on a game may wait before it just starts.
const gameExtrasLimit = 2 * time.Second

// openPage is what a command returns to move the catalogue. A nil loader goes
// back one page and loads it again.
type openPage struct {
	title   string
	loader  catalogLoader
	replace bool
	wait    pageWait
}

// pageWait says which keys a page takes while it loads. Home always works.
type pageWait int

const (
	waitNone pageWait = iota
	waitBack          // only Back, which cancels a lookup
	waitHold          // nothing, until a change to the save has finished
)

func (openPage) Error() string { return "open another page" }

type gameExtras struct {
	checkpoints []games.Checkpoint
	events      []games.Event
	backups     []games.SaveBackup
	eventSave   bool
}

func (x gameExtras) empty() bool {
	return len(x.checkpoints)+len(x.events)+len(x.backups) == 0 && !x.eventSave
}

// extras asks for everything at once. A failed or late answer counts as
// nothing, because it must never stop a game from starting. Events and backups
// belong to the game, so only the main list asks for them.
func (g gamesScreen) extras(ctx context.Context, game games.Game, save games.Save) gameExtras {
	limit := g.limit
	if limit == 0 {
		limit = gameExtrasLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var found gameExtras
	results := make(chan func(), 3)
	ask := func(fetch func() func()) { go func() { results <- fetch() }() }
	asked := 0
	if save == games.MainSave {
		asked = 2
		ask(func() func() {
			list, err := g.catalog.Events(ctx, game.ID)
			return func() {
				if err == nil {
					found.events, found.eventSave = list.Events, list.EventSave
				}
			}
		})
		ask(func() func() {
			list, err := g.catalog.SaveBackups(ctx, game.ID)
			return func() {
				if err == nil {
					found.backups = list
				}
			}
		})
	}
	if autoSave(game) {
		asked++
		ask(func() func() {
			list, err := g.catalog.Checkpoints(ctx, game.ID, save)
			return func() {
				if err != nil {
					return
				}
				for _, point := range list {
					if point.Compatible {
						found.checkpoints = append(found.checkpoints, point)
					}
				}
			}
		})
	}
	for range asked {
		select {
		case apply := <-results:
			apply()
		case <-ctx.Done():
			return found
		}
	}
	return found
}

// autoSave does not depend on the lookup: a catalog can take it without having
// checkpoint routes. GameCube has no checkpoints and refuses it.
func autoSave(game games.Game) bool { return game.SystemID != "gc" }

// choose looks a save up behind the usual loading page, so Home and Back cancel
// it. With nothing to choose from, the page asks to start the game instead.
func (g gamesScreen) choose(game games.Game, save games.Save) error {
	// A list that was shown once must never start a game on a later load.
	var listed atomic.Bool
	return openPage{title: game.Title, wait: waitBack, loader: func(ctx context.Context) (catalogPage, error) {
		found := g.extras(ctx, game, save)
		if found.empty() && !listed.Load() {
			return catalogPage{title: game.Title, start: func(ctx context.Context, actions <-chan input.Action) error {
				return g.launch(ctx, actions, game.ID, games.LaunchOptions{AutoSave: autoSave(game), Save: save})
			}}, nil
		}
		listed.Store(true)
		return g.startPage(game, save, found), nil
	}}
}

// startPage lists one save. The save and its checkpoints were fetched together,
// so they also travel together in every launch.
func (g gamesScreen) startPage(game games.Game, save games.Save, found gameExtras) catalogPage {
	start := func(key, title, detail, checkpoint string) catalogEntry {
		entry := command(title, func(ctx context.Context, actions <-chan input.Action) error {
			return g.launch(ctx, actions, game.ID, games.LaunchOptions{AutoSave: autoSave(game), CheckpointID: checkpoint, Save: save})
		})
		entry.key, entry.row.Detail, entry.fresh = key, detail, true
		return entry
	}
	// Events, restores and new event saves change what this list holds.
	page := catalogPage{title: game.Title, notice: "Choose where to start", reloadOnReturn: true,
		entries: []catalogEntry{start("save", "In-game save", "", "")}}
	if save == games.EventSave {
		page.notice = "Event save. Choose where to start"
	}
	if found.eventSave {
		entry := command("Event save", func(context.Context, <-chan input.Action) error {
			return g.choose(game, games.EventSave)
		})
		entry.key, entry.fresh = "event-save", true
		page.entries = append(page.entries, entry)
	}
	for _, point := range found.checkpoints {
		if point.Kind == "auto" {
			page.entries = append(page.entries, start("latest", "Latest checkpoint", g.when(point.Created), point.ID))
			break
		}
	}
	for _, point := range found.checkpoints {
		if point.Kind != "manual" {
			continue
		}
		name := point.Name
		if name == "" {
			name = "Checkpoint"
		}
		page.entries = append(page.entries, start("point:"+point.ID, name, g.when(point.Created), point.ID))
	}
	if len(found.events) > 0 {
		entry := link("Events", "", g.events(game))
		entry.key = "events"
		page.entries = append(page.entries, entry)
	}
	if len(found.backups) > 0 {
		entry := link("Save backups", "", g.backups(game))
		entry.key = "backups"
		page.entries = append(page.entries, entry)
	}
	return page
}

// when names a time in the TV's zone.
func (g gamesScreen) when(at time.Time) string {
	now := time.Now()
	if g.now != nil {
		now = g.now()
	}
	at = at.In(now.Location())
	switch at.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return "Today " + at.Format("15:04")
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return "Yesterday " + at.Format("15:04")
	}
	return at.Format("2 Jan 15:04")
}
