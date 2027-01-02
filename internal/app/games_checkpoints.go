package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/ui/eventscene"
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
	scene   *eventscene.State // on screen while loader runs
	show    *catalogPage      // the same for the page of a game
	ready   bool              // show is the whole page, so loader waits for a reload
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
	missed      bool            // an answer failed or came too late
	versions    *games.Versions // nil without an answer
	asked       bool            // versions came just now
	old         bool            // versions came before a game or a change, and the next answer is on its way
	looking     bool            // the first answer is on its way, so Remove has no place yet
}

// outdated keeps the names of the versions and nothing about their saves.
func (e gameExtras) outdated() gameExtras {
	if e.asked, e.old = false, true; e.versions != nil {
		list := *e.versions
		list.Known, e.versions = false, &list
	}
	return e
}

// extras asks for everything at once. A failed or late answer must never stop a
// game from starting. The event save row stays once found, whatever a later
// answer says. Without it a second OK could start the main save. Checkpoints go
// when the answer fails, because an old one must not pass for the latest.
// Events and backups belong to the game, so only the main list asks for them.
func (g gamesScreen) extras(ctx context.Context, game games.Game, save games.Save, found gameExtras) gameExtras {
	limit := g.limit
	if limit == 0 {
		limit = gameExtrasLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	found.checkpoints, found.missed, found.looking = nil, false, false
	source, grouped := g.catalog.(games.VersionCatalog)
	grouped = grouped && save == games.MainSave && !found.asked
	if grouped {
		// Without a new answer nobody knows what a game has just saved.
		found = found.outdated()
	}
	found.asked, found.old = false, false
	results := make(chan func(), 4)
	ask := func(fetch func() func()) { go func() { results <- fetch() }() }
	// An older service does not have all of them, and that is no failure.
	failed := func(err error) bool {
		found.missed = found.missed || err != nil && !errors.Is(err, games.ErrNoRoute)
		return err != nil
	}
	asked := 0
	if save == games.MainSave {
		asked = 2
		ask(func() func() {
			list, err := g.catalog.Events(ctx, game.ID)
			return func() {
				if !failed(err) {
					found.events, found.eventSave = list.Events, found.eventSave || list.EventSave
				}
			}
		})
		ask(func() func() {
			list, err := g.catalog.SaveBackups(ctx, game.ID)
			return func() {
				if !failed(err) {
					found.backups = list
				}
			}
		})
	}
	if grouped {
		asked++
		ask(func() func() {
			list, err := settledVersions(ctx, source, game.ID)
			return func() {
				if !failed(err) {
					found.versions = &list
				}
			}
		})
	}
	// The list shows checkpoints also with autosave off. GameCube has none.
	if game.SystemID != "gc" {
		asked++
		ask(func() func() {
			list, err := g.catalog.Checkpoints(ctx, game.ID, save)
			return func() {
				if !failed(err) {
					found.checkpoints = usable(list)
				}
			}
		})
	}
	for range asked {
		select {
		case apply := <-results:
			apply()
		case <-ctx.Done():
			found.missed = true
			return found
		}
	}
	return found
}

// usable gives the newest automatic checkpoint first and then those that the
// player made. The others need another emulator or are older automatic ones.
func usable(list []games.Checkpoint) (points []games.Checkpoint) {
	latest := slices.IndexFunc(list, func(p games.Checkpoint) bool { return p.Compatible && p.Kind == "auto" })
	if latest >= 0 {
		points = append(points, list[latest])
	}
	for _, point := range list {
		if point.Compatible && point.Kind == "manual" {
			points = append(points, point)
		}
	}
	return points
}

// autoSave follows the setting, not the lookup: a catalog can take it without
// having checkpoint routes. GameCube has no checkpoints and refuses it.
func (g gamesScreen) autoSave(game games.Game) bool {
	return game.SystemID != "gc" && g.autosave != nil && g.autosave.enabled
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
