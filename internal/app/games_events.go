package app

import (
	"context"
	"errors"
	"image"
	"regexp"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/eventscene"
)

// changes is held by each change to a save or to Recently played until it ends.
var changes sync.RWMutex

// changeLimit bounds a save change that must finish once it is sent.
const changeLimit = 20 * time.Second

// sendChange sends a change once and at once. Back, Home or a reload must
// neither cut it off nor send it again. The loader waits for its answer.
func sendChange(ctx context.Context, send func(context.Context) catalogPage) catalogLoader {
	var page catalogPage
	done := make(chan struct{})
	changes.RLock()
	go func() {
		defer close(done)
		defer changes.RUnlock()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changeLimit)
		defer cancel()
		page = send(ctx)
	}()
	return func(context.Context) (catalogPage, error) {
		<-done
		return page, nil
	}
}

// settled waits until no change is running. It never blocks a new one, which
// a waiting Lock would do.
func settled(ctx context.Context) error {
	for !changes.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	changes.Unlock()
	return nil
}

func (g gamesScreen) events(game games.Game, artwork image.Image) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		list, err := g.catalog.Events(ctx, game.ID)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: "Events", notice: "Goes to your event save. Your main save stays as it is."}
		if len(list.Events) == 0 {
			page.notice = "No events for this game."
			return page, nil
		}
		page.scene = &eventscene.State{Game: game.Title}
		for _, event := range list.Events {
			page.scene.Events = append(page.scene.Events, eventscene.Event{ID: event.ID, Title: event.Title, Detail: event.Detail, Group: string(event.Group)})
		}
		for i, event := range list.Events {
			scene := *page.scene
			scene.Selected = i
			entry := link(event.Title, "", g.preview(game, scene, artwork))
			entry.key, entry.scene = event.ID, &scene
			page.entries = append(page.entries, entry)
		}
		return page, nil
	}
}

var boxPlace = regexp.MustCompile(`PC box \d+(, slot \d+)?`)

var errEventText = errors.New("The event text does not fit on the screen, so it can't be confirmed here.")

// preview asks before the selected event changes the save.
func (g gamesScreen) preview(game games.Game, scene eventscene.State, artwork image.Image) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		scene := scene // a late lookup can still run beside the next one
		eventID := scene.Events[scene.Selected].ID
		preview, err := g.catalog.PreviewEvent(ctx, game.ID, eventID)
		if err != nil {
			return catalogPage{}, err
		}
		if preview.Title != scene.Events[scene.Selected].Title {
			// Nobody can agree to another event than the one that was chosen.
			again := command("Load the events again", closePage)
			again.fresh = true
			return catalogPage{title: "Events", notice: "The event list has changed.", entries: []catalogEntry{again}}, nil
		}
		scene.Title = preview.Title
		// Only the preview names the box. The digest makes sure that the change
		// is still the same one.
		for _, change := range preview.Changes {
			if place := boxPlace.FindString(change); place != "" {
				scene.Place = place
			}
		}
		cancel := command("Cancel", closePage)
		add := command("Add to event save", func(ctx context.Context, _ <-chan input.Action) error {
			sent := sendChange(ctx, func(ctx context.Context) catalogPage {
				collect, err := g.catalog.ApplyEvent(ctx, game.ID, eventID, preview.Digest)
				if err != nil {
					back := command("Back to events", closePage)
					return scenePage(scene, eventscene.Failed, err.Error(), nil, back)
				}
				start := command("Start event save", func(context.Context, <-chan input.Action) error {
					return g.choose(game, games.EventSave, artwork, nil)
				})
				return scenePage(scene, eventscene.Ready, collect, nil, start, command("Done", closePage))
			})
			applying := scene
			applying.Step = eventscene.Applying
			return openPage{title: preview.Title, replace: true, wait: waitHold, loader: sent, scene: &applying}
		})
		return scenePage(scene, eventscene.Review, preview.Collect, preview.Changes, cancel, add), nil
	}
}

func closePage(context.Context, <-chan input.Action) error { return openPage{} }

// scenePage is a dialog over the event. The last button has the focus. No
// button takes a held OK, or one from before the dialog was on screen.
func scenePage(scene eventscene.State, step eventscene.Step, collect string, lines []string, buttons ...catalogEntry) catalogPage {
	scene.Step, scene.Collect, scene.Lines = step, collect, lines
	for i := range buttons {
		buttons[i].fresh = true
		scene.Buttons = append(scene.Buttons, buttons[i].row.Title)
	}
	return catalogPage{title: scene.Title, confirms: true, scene: &scene, entries: buttons, initialFocus: len(buttons) - 1}
}

func (g gamesScreen) backups(game games.Game) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		backups, err := g.catalog.SaveBackups(ctx, game.ID)
		if err != nil {
			return catalogPage{}, err
		}
		// A restore adds a backup, so the list loads again on the way back.
		page := catalogPage{title: "Save backups", notice: "Choose an event save to restore", reloadOnReturn: true}
		if len(backups) == 0 {
			page.notice = "No save backups yet."
		}
		for _, backup := range backups {
			reason := "Before an event"
			if backup.Reason == "restore" {
				reason = "Before a restore"
			}
			when := g.when(backup.Created)
			entry := link(when, reason, func(context.Context) (catalogPage, error) {
				return confirmPage(when, "Restore the event save?", "Restore",
					reason+". The present event save is backed up first. Your main save stays as it is.",
					func(ctx context.Context) (string, string, error) {
						err := g.catalog.RestoreBackup(ctx, game.ID, backup.ID)
						return "Event save restored", "Start Event save to use it.", err
					}), nil
			})
			entry.key = backup.ID
			page.entries = append(page.entries, entry)
		}
		return page, nil
	}
}

// confirmPage has one entry that changes the save. A note then replaces the
// page, so the change can't be sent twice from it.
func confirmPage(title, notice, action, summary string, change func(context.Context) (string, string, error)) catalogPage {
	entry := command(action, func(ctx context.Context, _ <-chan input.Action) error {
		note := sendChange(ctx, func(ctx context.Context) catalogPage {
			done, detail, err := change(ctx)
			if err != nil {
				done, detail = err.Error(), ""
			}
			leave := command("Done", func(context.Context, <-chan input.Action) error { return openPage{} })
			leave.row.Summary = detail
			return catalogPage{title: title, notice: done, entries: []catalogEntry{leave}}
		})
		return openPage{title: title, replace: true, wait: waitHold, loader: note}
	})
	// A held OK must not confirm the page that it just opened.
	entry.row.Summary, entry.fresh = summary, true
	return catalogPage{title: title, notice: notice, confirms: true, entries: []catalogEntry{entry}}
}

// removePage asks before an entry leaves Recently played. Cancel comes first.
// After removal it closes itself and the choice page, so the list loads again.
func removePage(title, notice string, remove func(context.Context) error) catalogPage {
	cancel := command("Cancel", func(context.Context, <-chan input.Action) error { return openPage{} })
	confirm := command("Remove", func(ctx context.Context, _ <-chan input.Action) error {
		sent := sendChange(ctx, func(ctx context.Context) catalogPage {
			if err := remove(ctx); err != nil {
				return removePage(title, err.Error(), remove)
			}
			return catalogPage{closes: 2}
		})
		return openPage{title: title, replace: true, wait: waitHold, loader: sent}
	})
	cancel.fresh, confirm.fresh = true, true
	return catalogPage{title: title, notice: notice, confirms: true, entries: []catalogEntry{cancel, confirm}}
}
