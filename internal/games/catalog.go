package games

import (
	"context"
	"io"
)

// Catalog is the iglo-games TV API v1 in docs/retro-gaming.md, 2026-12-21.
type Catalog interface {
	Systems(context.Context) ([]System, error)
	Games(ctx context.Context, systemID, query, cursor string) (Page, error)
	Cover(context.Context, string) (io.ReadCloser, error)
	Prepare(ctx context.Context, gameID, requestID string, options LaunchOptions) (Launch, error)
	Cancel(context.Context, string) error
}

// RecentCatalog lists games started on this TV, newest first. Checked
// iglo-games TV API v1 in internal/tv/recent.go and internal/history
// on 2026-12-21.
type RecentCatalog interface {
	Recent(context.Context) ([]Game, error)
}

type System struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Page struct {
	Games      []Game `json:"games"`
	NextCursor string `json:"next_cursor"`
}

type Game struct {
	ID        string `json:"id"`
	SystemID  string `json:"system_id"`
	Title     string `json:"title"`
	FullTitle string `json:"full_title,omitempty"`
	HasCover  bool   `json:"has_cover"`
}

type LaunchOptions struct {
	AutoSave bool `json:"auto_save,omitempty"`
}

type Launch struct {
	ID  string `json:"id"`
	App string `json:"app"`
}
