package games

import (
	"context"
	"encoding/json"
	"io"
	"time"
)

// Catalog is the iglo-games TV API v1 in docs/retro-gaming.md, 2026-12-21.
type Catalog interface {
	Systems(context.Context) ([]System, error)
	Games(ctx context.Context, systemID, query, cursor string) (Page, error)
	Cover(context.Context, string) (io.ReadCloser, error)
	Prepare(ctx context.Context, gameID, requestID string, options LaunchOptions) (Launch, error)
	Cancel(context.Context, string) error
	// Checkpoints, events and save backups are the routes in
	// docs/game-checkpoints-events.md, 2026-12-30. Lists are newest first.
	Checkpoints(ctx context.Context, gameID string, save Save) ([]Checkpoint, error)
	// Events, previews and backups all act on the event save.
	Events(ctx context.Context, gameID string) (EventList, error)
	PreviewEvent(ctx context.Context, gameID, eventID string) (EventPreview, error)
	// ApplyEvent returns where to collect the gift in game.
	ApplyEvent(ctx context.Context, gameID, eventID, digest string) (string, error)
	SaveBackups(ctx context.Context, gameID string) ([]SaveBackup, error)
	RestoreBackup(ctx context.Context, gameID, backupID string) error
}

// RecentCatalog lists games started on this TV, newest first. Checked
// iglo-games TV API v1 in internal/tv/recent.go and internal/history
// on 2026-12-21.
type RecentCatalog interface {
	Recent(context.Context) ([]Game, error)
}

// RecentRemover takes entries off that list. Saves and checkpoints stay.
type RecentRemover interface {
	RemoveRecent(ctx context.Context, gameID string, save Save) error
}

type System struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Page struct {
	Games      []Game `json:"games"`
	NextCursor string `json:"next_cursor"`
	Grouped    bool   `json:"grouped"` // each entry is a game with all its files
}

type Game struct {
	ID        string `json:"id"`
	SystemID  string `json:"system_id"`
	Title     string `json:"title"`
	FullTitle string `json:"full_title,omitempty"`
	HasCover  bool   `json:"has_cover"`
	// Save is set on a recent entry for the event save.
	Save Save `json:"save,omitempty"`
	// Versions counts the files of a grouped entry, whose ID is the default one.
	// Version is the label of the file with this ID.
	Versions int    `json:"versions,omitempty"`
	Version  string `json:"version,omitempty"`
}

type Launch struct {
	ID  string `json:"id"`
	App string `json:"app"`
}

// LaunchOptions asks for automatic checkpoints, and may resume from one.
// CheckpointID needs AutoSave, and must be a checkpoint of the same Save.
type LaunchOptions struct {
	AutoSave     bool
	CheckpointID string
	Save         Save
}

// Save picks one of a game's saves. Each has its own checkpoints.
type Save string

const (
	MainSave Save = ""
	// EventSave is the copy that events change. The main save stays as it is.
	EventSave Save = "event"
)

type EventList struct {
	Events []Event `json:"events"`
	// EventSave says that the event save exists.
	EventSave bool `json:"event_save"`
}

type Checkpoint struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"` // "auto" or "manual"
	Name       string    `json:"name"`
	Created    time.Time `json:"created_at"`
	Compatible bool      `json:"compatible"`
}

type Event struct {
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	Detail string     `json:"detail"`
	Group  EventGroup `json:"group"`
}

// EventGroup is empty for an older catalog and for a group this app does not
// know. A wrong value never costs the whole list.
type EventGroup string

const (
	EventTickets EventGroup = "tickets"
	EventPokemon EventGroup = "pokemon"
	EventEggs    EventGroup = "eggs"
)

func (g *EventGroup) UnmarshalJSON(data []byte) error {
	*g = ""
	var name string
	if json.Unmarshal(data, &name) == nil {
		switch known := EventGroup(name); known {
		case EventTickets, EventPokemon, EventEggs:
			*g = known
		}
	}
	return nil
}

type EventPreview struct {
	Digest  string   `json:"digest"`
	Title   string   `json:"title"`
	Changes []string `json:"changes"`
	Collect string   `json:"collect"`
}

type SaveBackup struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created_at"`
	Reason  string    `json:"reason"` // "event" or "restore"
}
