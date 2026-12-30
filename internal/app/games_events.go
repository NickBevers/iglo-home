package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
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

func (g gamesScreen) events(game games.Game) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		list, err := g.catalog.Events(ctx, game.ID)
		if err != nil {
			return catalogPage{}, err
		}
		page := catalogPage{title: "Events", notice: "Gifts go to your event save. Your main save stays as it is."}
		if len(list.Events) == 0 {
			page.notice = "No events for this game."
		}
		for _, event := range list.Events {
			// A row clips a long description. The pane beside it wraps.
			entry := link(event.Title, "", g.preview(game, event.ID))
			entry.row.Summary = event.Detail
			page.entries = append(page.entries, entry)
		}
		return page, nil
	}
}

func (g gamesScreen) preview(game games.Game, eventID string) catalogLoader {
	return func(ctx context.Context) (catalogPage, error) {
		preview, err := g.catalog.PreviewEvent(ctx, game.ID, eventID)
		if err != nil {
			return catalogPage{}, err
		}
		return confirmPage(preview.Title, "Your main save stays as it is.", "Add to save",
			strings.Join(preview.Changes, " ")+" Where to collect: "+preview.Collect,
			func(ctx context.Context) (string, string, error) {
				collect, err := g.catalog.ApplyEvent(ctx, game.ID, eventID, preview.Digest)
				return "Gift added to your event save", "Start Event save to collect it. " + collect, err
			}), nil
	}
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
