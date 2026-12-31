package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
)

const versionsKey = "versions"

var errVersions = errors.New("Could not look for your save")

// settledVersions waits for a choice, a restore or a gift that is on its way,
// also from before Home. So choices reach the service one after the other.
func settledVersions(ctx context.Context, source games.VersionCatalog, id string) (games.Versions, error) {
	if err := settled(ctx); err != nil {
		return games.Versions{}, err
	}
	return source.Versions(ctx, id)
}

// chooseGroup opens an entry that stands for several files. Only the service
// knows which one has the save, so Start waits for that answer. The other
// lookups follow beside the page.
func (g gamesScreen) chooseGroup(source games.VersionCatalog, game games.Game, artwork image.Image, forget forgetGame) error {
	g = g.visiting(game, artwork)
	show := catalogPage{title: game.Title, reloadOnReturn: true, game: g.page(games.MainSave)}
	show.game.Detail = "Looking for your save"
	show.put("save", gamepage.Item{Icon: gamescene.StartIcon, Name: "Start", Detail: show.game.Detail}, nil)
	return openPage{title: game.Title, wait: waitBack, show: &show, loader: func(ctx context.Context) (catalogPage, error) {
		list, err := settledVersions(ctx, source, game.ID)
		if errors.Is(err, games.ErrNoRoute) {
			err = errVersions // it was there for the list
		}
		if err != nil {
			return catalogPage{}, err
		}
		found := gameExtras{looking: true, versions: &list, asked: true}
		next := g.lookup(fileOf(list, list.Start, game), games.MainSave, artwork, found, forget)
		page := *next.show
		page.refreshLoader, page.refresh = next.loader, time.Millisecond
		return page, nil
	}}
}

// fileOf gives the file of a version. The name and the box art on the page
// belong to the game.
func fileOf(list games.Versions, id string, game games.Game) games.Game {
	for _, version := range list.List {
		if version.ID == id {
			game.ID, game.FullTitle, game.Version = version.ID, version.FullTitle, version.Version
			break
		}
	}
	return game
}

// tellVersions shows on the page of a file what the service told about it and
// the other versions.
func (g gamesScreen) tellVersions(page *catalogPage, game games.Game, found gameExtras, artwork image.Image, forget forgetGame) {
	list := found.versions
	if list == nil {
		return
	}
	state, start := &page.game.State, &page.game.Items[0]
	at := slices.IndexFunc(list.List, func(v games.Version) bool { return v.ID == game.ID })
	label := versionLabel(game)
	switch {
	case !list.Known && !found.old:
		start.Detail = "Your saves could not be read"
		if state.Note = "Your saves could not be read"; len(list.List) > 1 {
			state.Note += ". Another version can have one."
		}
	case at < 0: // a second disc, or a version beyond the end of the list
	default:
		version := list.List[at]
		label = version.Version
		if version.Title != g.visit.Title {
			state.Note = "Called " + version.Title
		}
		if found.old {
			break
		}
		if version.Save.IsZero() {
			start.Detail = "This version has no in-game save yet"
		}
		if kept, _ := lastSave(version); kept.IsZero() {
			start.Detail = "This version has no save yet"
			if other := newest(list.List); other != nil {
				state.Note = "Your save is in another version: " + other.Version
			}
		}
	}
	if found.old {
		start.Detail = "Looking for your save"
	}
	page.entries[0].row.Detail = start.Detail
	if len(list.List) < 2 {
		if label != "" && !found.looking {
			state.Detail = label
		}
		return
	}
	state.Version, state.Versions = label, fmt.Sprintf("%d versions", len(list.List))
	page.entries = append(page.entries, catalogEntry{key: versionsKey, fresh: true, run: func(context.Context, <-chan input.Action) error {
		show := g.versionsPage(*list, game, artwork, forget)
		if found.old {
			show.game.Detail = keepSaves
		}
		return openPage{title: show.title, show: &show, ready: true, loader: func(context.Context) (catalogPage, error) { return show, nil }}
	}})
}

// lastSave gives the newest of what a version keeps, and what that is.
func lastSave(version games.Version) (at time.Time, name string) {
	for _, one := range []struct {
		at   time.Time
		name string
	}{{version.Save, "Save"}, {version.EventSave, "Event save"}, {version.Checkpoint, "Checkpoint"}} {
		if at.IsZero() && !one.at.IsZero() {
			at, name = one.at, one.name
		}
	}
	return at, name
}

// newest is the version that was played last, or nil without any save.
func newest(list []games.Version) (last *games.Version) {
	when := func(v *games.Version) time.Time { return latest(v.Save, v.EventSave, v.Checkpoint) }
	for i := range list {
		if at := when(&list[i]); !at.IsZero() && (last == nil || at.After(when(last))) {
			last = &list[i]
		}
	}
	return last
}

const keepSaves = "Each version keeps its own saves"

// versionsPage lists the files of a game. OK chooses one and starts nothing.
func (g gamesScreen) versionsPage(list games.Versions, game games.Game, artwork image.Image, forget forgetGame) catalogPage {
	page := catalogPage{title: "Versions", game: g.page(games.MainSave)}
	page.game.List, page.game.Detail = page.title, keepSaves
	if !list.Known {
		page.game.Detail = "Your saves could not be read"
	}
	icon := gamescene.PlaceOf(g.visit.system).Icon()
	for i, version := range list.List {
		item := gamepage.Item{Icon: icon, Name: version.Version, Action: "Choose"}
		var details []string
		if at, name := lastSave(version); list.Known && !at.IsZero() {
			item.Icon = gamescene.EventSaveIcon
			details = append(details, name+" from "+strings.Replace(strings.Replace(g.when(at), "Today", "today", 1), "Yesterday", "yesterday", 1))
		}
		if version.Title != g.visit.Title {
			details = append(details, "Called "+version.Title)
		}
		if version.Default {
			details = append(details, "Default version")
		}
		if item.Detail = strings.Join(details, ". "); item.Detail == "" && list.Known {
			item.Detail = "No save yet"
		}
		if version.ID == game.ID {
			item.Mark, page.initialFocus = "Chosen", i
		}
		page.put(version.ID, item, func(ctx context.Context, _ <-chan input.Action) error {
			if version.ID == game.ID && version.Chosen {
				return openPage{}
			}
			return g.setVersion(ctx, page, i, list, fileOf(list, version.ID, game), artwork, forget)
		})
	}
	return page
}

// setVersion keeps a choice. The page of the game then shows the chosen file.
// Until the service has it, and also when that fails, nothing changes.
func (g gamesScreen) setVersion(ctx context.Context, page catalogPage, at int, list games.Versions, file games.Game, artwork image.Image, forget forgetGame) error {
	state := page.game.State
	state.At, state.Detail = at, "Choosing "+file.Version
	show := catalogPage{title: page.title, game: &gamePage{State: state, visit: g.visit}}
	source := g.catalog.(games.VersionCatalog)
	return openPage{title: page.title, replace: true, wait: waitHold, show: &show, loader: sendChange(ctx, func(ctx context.Context) catalogPage {
		if err := source.ChooseVersion(ctx, file.ID); err != nil {
			page.notice, page.initialFocus = err.Error(), at
			return page
		}
		list.List = slices.Clone(list.List)
		for i := range list.List {
			list.List[i].Chosen = i == at
		}
		// The list can be from before a game. The page loads, so it asks again.
		below := g.lookup(file, games.MainSave, artwork, gameExtras{looking: true, versions: &list}, forget)
		return catalogPage{closes: 1, below: &below}
	})}
}

var brackets = regexp.MustCompile(`\(([^()]*)\)`)

// versionLabel names the file of a game from Recently played, which comes
// without the label that the service makes.
func versionLabel(game games.Game) string {
	if game.Version != "" {
		return game.Version
	}
	var parts []string
	for _, match := range brackets.FindAllStringSubmatch(game.FullTitle, -1) {
		part := strings.TrimSpace(match[1])
		if number, ok := strings.CutPrefix(part, "Rev "); ok {
			part = "revision " + number
		}
		if at := strings.LastIndex(part, ", "); at >= 0 && len(parts) == 0 {
			part = part[:at] + " and " + part[at+2:]
		}
		if part != "" && !languages.MatchString(part) {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ", ")
}

// languages is a list like "En,Fr,De", which says little on a TV.
var languages = regexp.MustCompile(`^[A-Z][a-z](-[A-Z][A-Za-z]+)?([,+][A-Z][a-z](-[A-Z][A-Za-z]+)?)*$`)
